//go:build ios

package ios

import (
	"fmt"
	"sync"
	"sync/atomic"
	"weak"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/internal/apple/objc"
)

type actionHandlerNoMut interface {
	DoAction(request a11y.ActionRequest)
}

type actionHandlerWrapper struct {
	mu    sync.Mutex
	inner a11y.ActionHandler
}

func newActionHandlerWrapper(inner a11y.ActionHandler) *actionHandlerWrapper {
	return &actionHandlerWrapper{inner: inner}
}

func (w *actionHandlerWrapper) DoAction(request a11y.ActionRequest) {
	if w == nil || w.inner == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.inner.DoAction(request)
}

// Context is the state shared between an iOS adapter and its cached UIAccessibilityElement proxies.
type Context struct {
	view              *weakID
	treeLock          sync.RWMutex
	tree              *consumer.Tree
	actionHandler     actionHandlerNoMut
	scaleFactorMu     sync.RWMutex
	scaleFactor       float64
	platformNodesLock sync.Mutex
	platformNodes     map[consumer.NodeID]objc.ID
	released          atomic.Bool
}

// String formats the context for diagnostics.
func (c *Context) String() string {
	c.platformNodesLock.Lock()
	count := len(c.platformNodes)
	c.platformNodesLock.Unlock()
	return fmt.Sprintf("Context { view: %p, tree: %p, platform_nodes: %d }", c.view, c.tree, count)
}

func newContext(view *weakID, tree *consumer.Tree, scaleFactor float64, actionHandler actionHandlerNoMut) *Context {
	return &Context{
		view:          view,
		tree:          tree,
		actionHandler: actionHandler,
		scaleFactor:   EffectiveScaleFactor(scaleFactor),
		platformNodes: make(map[consumer.NodeID]objc.ID),
	}
}

func (c *Context) readTree() (*consumer.Tree, func()) {
	c.treeLock.RLock()
	return c.tree, c.treeLock.RUnlock
}

func (c *Context) writeTree() (*consumer.Tree, func()) {
	c.treeLock.Lock()
	return c.tree, c.treeLock.Unlock
}

func (c *Context) weak() weak.Pointer[Context] {
	return weak.Make(c)
}

func (c *Context) getScaleFactor() float64 {
	c.scaleFactorMu.RLock()
	defer c.scaleFactorMu.RUnlock()
	return c.scaleFactor
}

func (c *Context) setScaleFactor(scale float64) {
	c.scaleFactorMu.Lock()
	c.scaleFactor = EffectiveScaleFactor(scale)
	c.scaleFactorMu.Unlock()
}

func (c *Context) getOrCreatePlatformNode(id consumer.NodeID) objc.ID {
	c.platformNodesLock.Lock()
	if result, ok := c.platformNodes[id]; ok {
		c.platformNodesLock.Unlock()
		return result
	}
	c.platformNodesLock.Unlock()

	view := c.view.load()
	if view == objc.Nil {
		return objc.Nil
	}
	defer objc.Release(view)

	created := newPlatformNode(view, c.weak(), id)

	c.platformNodesLock.Lock()
	if c.released.Load() {
		c.platformNodesLock.Unlock()
		objc.Release(created)
		return objc.Nil
	}
	if existing, ok := c.platformNodes[id]; ok {
		c.platformNodesLock.Unlock()
		objc.Release(created)
		return existing
	}
	c.platformNodes[id] = created
	c.platformNodesLock.Unlock()
	return created
}

func (c *Context) removePlatformNode(id consumer.NodeID) (objc.ID, bool) {
	c.platformNodesLock.Lock()
	defer c.platformNodesLock.Unlock()
	result, ok := c.platformNodes[id]
	delete(c.platformNodes, id)
	return result, ok
}

func (c *Context) doAction(request a11y.ActionRequest) {
	c.actionHandler.DoAction(request)
}

func (c *Context) refreshFrames() {
	if c.released.Load() {
		return
	}
	c.platformNodesLock.Lock()
	snapshot := make(map[consumer.NodeID]objc.ID, len(c.platformNodes))
	for id, elem := range c.platformNodes {
		snapshot[id] = objc.Retain(elem)
	}
	c.platformNodesLock.Unlock()

	scale := c.getScaleFactor()
	tree, unlock := c.readTree()
	frames := make(map[objc.ID]objc.CGRect, len(snapshot))
	for id, elem := range snapshot {
		if node, ok := tree.State().NodeByID(id); ok {
			if rect, hasBounds := NodeFrameInContainerSpace(&node, scale); hasBounds {
				frames[elem] = objc.MakeCGRect(rect.X, rect.Y, rect.Width, rect.Height)
			}
		}
	}
	unlock()

	for _, elem := range snapshot {
		if frame, ok := frames[elem]; ok {
			objc.SendVoid(elem, objc.Sel("setAccessibilityFrameInContainerSpace:"), frame)
		}
		objc.Release(elem)
	}
}

// Release releases all cached UIAccessibilityElement proxies and invalidates weak context handles.
func (c *Context) Release() {
	if c.released.Swap(true) {
		return
	}
	c.platformNodesLock.Lock()
	nodes := c.platformNodes
	c.platformNodes = make(map[consumer.NodeID]objc.ID)
	c.platformNodesLock.Unlock()
	for _, platformNode := range nodes {
		clearPlatformNodeState(platformNode)
		objc.Release(platformNode)
	}
}

func upgradeContext(p weak.Pointer[Context]) (*Context, bool) {
	c := p.Value()
	if c == nil || c.released.Load() {
		return nil, false
	}
	return c, true
}
