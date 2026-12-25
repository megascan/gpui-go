package gpui

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/scheduler"
)

var (
	_ AppContext        = (*App)(nil)
	_ AppContext        = (*Context[counter])(nil)
	_ AppContext        = (*AsyncApp)(nil)
	_ AppContext        = AppRefMut{}
	_ BorrowAppContext  = (*App)(nil)
	_ BorrowAppContext  = (*Context[counter])(nil)
	_ scheduler.Awaiter = (*AsyncApp)(nil)

	_ InteractiveElement         = (*Div)(nil)
	_ Styler                     = (*Div)(nil)
	_ ParentElement              = (*Div)(nil)
	_ IntoElement                = (*Div)(nil)
	_ IntoElement                = (*Stateful[*Div])(nil)
	_ StatefulInteractiveElement = (*Stateful[*Div])(nil)
	_ IntoElement                = AnyElement{}
	_ IntoElement                = Entity[counter]{}

	_ Element[struct{}, int]            = (*quadElement)(nil)
	_ ElementA11y                       = (*quadElement)(nil)
	_ ElementA11y                       = (*Img)(nil)
	_ ElementA11y                       = (*Svg)(nil)
	_ ElementA11ySyntheticChildren[int] = (*quadElement)(nil)
	_ Render[counter]                   = (*counter)(nil)
	_ RenderOnce                        = button{}
	_ Action                            = noop{}
	_ Focusable                         = (*counter)(nil)
)

type counter struct {
	count int
	focus FocusHandle
}

func (c *counter) Render(window *Window, cx *Context[counter]) IntoElement {
	return NewDiv().Flex().SizeFull().ChildText("count")
}

func (c *counter) FocusHandle(cx *App) FocusHandle {
	return c.focus.Clone()
}

type changed struct{ by int }

type button struct{ label string }

func (b button) Render(window *Window, cx *App) IntoElement {
	return NewDiv().ID("button").OnClick(func(*ClickEvent, *Window, *App) {}).ChildText(b.label)
}

type quadElement struct{ bounds Bounds[Pixels] }

func (q *quadElement) ElementID() (ElementID, bool)    { return ElementID{}, false }
func (q *quadElement) SourceLocation() *SourceLocation { return nil }

func (q *quadElement) RequestLayout(id *GlobalElementID, insp *InspectorElementID, w *Window, cx *App) (LayoutID, struct{}) {
	return w.RequestLayout(Style{}, nil, cx), struct{}{}
}

func (q *quadElement) Prepaint(id *GlobalElementID, insp *InspectorElementID, bounds Bounds[Pixels], rl *struct{}, w *Window, cx *App) int {
	w.InsertHitbox(bounds, HitboxBehavior(0))
	return 1
}

func (q *quadElement) Paint(id *GlobalElementID, insp *InspectorElementID, bounds Bounds[Pixels], rl *struct{}, pp *int, w *Window, cx *App) {
	w.PaintQuad(PaintQuad{})
}

func (q *quadElement) A11yRole() (a11y.Role, bool)                                 { return a11y.Role(0), false }
func (q *quadElement) WriteA11yInfo(node *a11y.Node)                               {}
func (q *quadElement) ElementA11ySyntheticChildren(pp *int, b *A11ySubtreeBuilder) {}

type noop struct{}

func (noop) Name() string                { return "test::Noop" }
func (noop) BoxedClone() Action          { return noop{} }
func (noop) PartialEq(other Action) bool { _, ok := other.(noop); return ok }

type settings struct{ theme string }

var _ = func(cx *App, acx *AsyncApp, vcx VisualContext, cell *AppCell, t *testing.T) {
	e := cx.New(func(cx *Context[counter]) *counter { return &counter{} })
	defer e.Release()
	var _ Entity[counter] = AppContextNew(cx, func(cx *Context[counter]) *counter { return &counter{} })
	var _ Entity[counter] = acx.New(func(cx *Context[counter]) *counter { return &counter{} })

	r := AppContextReserveEntity[counter](cx)
	var _ EntityID = r.EntityID()
	var _ Entity[counter] = AppContextInsertEntity(cx, r, func(cx *Context[counter]) *counter { return &counter{} })
	var _ Reservation[counter] = cx.ReserveEntity[counter]()

	e.Update(cx, func(c *counter, cx *Context[counter]) {
		c.count++
		cx.Notify()
		cx.Emit(changed{by: 1})
	})
	var _ int = e.UpdateR(cx, func(c *counter, cx *Context[counter]) int { return c.count })
	var _ int = AppContextUpdateEntity(acx, e, func(c *counter, cx *Context[counter]) int { return c.count })
	var _ int = AppContextReadEntity(cx, e, func(c *counter, cx *App) int { return c.count })
	var _ int = e.ReadWith(cx, func(c *counter, cx *App) int { return c.count })
	var _ *counter = e.Read(cx)
	var _ EntityID = e.EntityID()
	var _ AnyEntity = e.IntoAny()
	var _ error = e.UpdateIn(vcx, func(c *counter, w *Window, cx *Context[counter]) {})
	var _, _ = e.UpdateInR(vcx, func(c *counter, w *Window, cx *Context[counter]) int { return 0 })

	weak := e.Downgrade()
	if strong, ok := weak.Upgrade(); ok {
		strong.Release()
	}
	var _ error = weak.Update(cx, func(c *counter, cx *Context[counter]) {})

	b := AppContextAsMut(cx, e)
	b.Get().count++
	b.Release()

	var _, _ = AppContextUpdateWindow(cx, AnyWindowHandle{}, func(root AnyView, w *Window, cx *App) int { return 0 })
	var _, _ = AppContextWithWindow(cx, e.EntityID(), func(w *Window, cx *App) bool { return true })
	var _, _ = AppContextReadWindow(cx, WindowHandle[counter]{}, func(root Entity[counter], cx *App) int { return 0 })
	var _ string = AppContextReadGlobal(cx, func(s *settings, cx *App) string { return s.theme })
	var _ string = cx.ReadGlobal(func(s *settings, cx *App) string { return s.theme })

	task := AppContextBackgroundSpawn(cx, func(s *scheduler.Scope) (int, error) { return 42, nil })
	var _ *Task[int] = cx.BackgroundSpawn(func(s *scheduler.Scope) (int, error) { return 0, nil })
	fg := cx.Spawn(func(acx *AsyncApp) (int, error) {
		v, err := task.Await(acx)
		acx.Update(func(cx *App) {})
		return v + acx.UpdateR(func(cx *App) int { return 1 }), err
	})
	fg.Detach()

	SetGlobal(cx, settings{theme: "dark"})
	UpdateGlobal(cx, func(s *settings, cx *App) { s.theme = "light" })
	var _ int = UpdateGlobalR(cx, func(s *settings, cx *App) int { return len(s.theme) })
	UpdateDefaultGlobal(cx, func(s *settings, cx *App) {})

	sub := cx.Observe(e, func(e Entity[counter], cx *App) {})
	sub.Detach()
	cx.Defer(func(cx *App) {})

	var _ Entity[counter] = cx.New(func(ccx *Context[counter]) *counter {
		ccx.Observe(e, func(this *counter, e Entity[counter], cx *Context[counter]) {}).Unsubscribe()
		ccx.Subscribe(e, func(this *counter, e Entity[counter], ev *changed, cx *Context[counter]) {}).Detach()
		ccx.Spawn(func(this WeakEntity[counter], acx *AsyncApp) (struct{}, error) {
			return struct{}{}, this.Update(acx, func(c *counter, cx *Context[counter]) {})
		}).Detach()
		var _ func(*ClickEvent, *Window, *App) = ccx.Listener(func(this *counter, ev *ClickEvent, w *Window, cx *Context[counter]) {})
		UpdateGlobal(ccx, func(s *settings, cx *Context[counter]) {})
		var _ Entity[counter] = ccx.New(func(cx *Context[counter]) *counter { return &counter{} })
		return &counter{}
	})

	var _, _ = VisualContextNewWindowEntity(vcx, func(w *Window, cx *Context[counter]) *counter { return &counter{} })
	var _, _ = VisualContextUpdateWindowEntity(vcx, e, func(c *counter, w *Window, cx *Context[counter]) int { return 0 })
	var _, _ = VisualContextReplaceRootView(vcx, func(w *Window, cx *Context[counter]) *counter { return &counter{} })
	var _ error = VisualContextFocus(vcx, e)
	var _ AnyWindowHandle = vcx.WindowHandle()

	var _, _ = cx.OpenWindow(DefaultWindowOptions(), func(w *Window, cx *App) Entity[counter] {
		return cx.New(func(cx *Context[counter]) *counter { return &counter{} })
	})

	ref := cell.Borrow()
	var _ *App = ref.Get()
	ref.Release()
	mut := cell.BorrowMut()
	defer mut.Release()
	if m, err := cell.TryBorrowMut(); err == nil {
		m.Release()
	}

	var w *Window
	var _ ArenaClearNeeded = w.Draw(cx)
	var _ int = w.WithElementState(&GlobalElementID{}, func(state Option[int], w *Window) (int, int) {
		v, _ := state.Get()
		return v, v + 1
	})
	var _ bool = w.DispatchKeystroke(Keystroke{Key: "a", Modifiers: Modifiers{Control: true}}, cx)
	var _ DispatchEventResult = w.DispatchEvent(nil, cx)
	w.Refresh()
	w.OnNextFrame(func(w *Window, cx *App) {})
	w.RequestAnimationFrame()
	var _ ContentMask[Pixels] = ContentMask[Pixels]{Bounds: Bounds[Pixels]{}}
	var _ DispatchPhase = DispatchPhaseCapture

	var d *Div = NewDiv().Flex().SizeFull()
	var s *Stateful[*Div] = d.ID("root").OnClick(func(*ClickEvent, *Window, *App) {}).Flex()
	s = s.Child(button{label: "x"}.Render(w, cx)).Children(SharedString("a"), NewDiv())
	var _ *Div = d.When(true, func(d *Div) *Div { return d.SizeFull() })
	var _ int = d.Map(func(d *Div) int { return 0 })
	any := NewAnyElement(&quadElement{})
	any.RequestLayout(w, cx)
	var _ Size[Pixels] = any.LayoutAsRoot(SizeOf[AvailableSpace]{}, w, cx)
	any.PrepaintAt(Point[Pixels]{}, w, cx)
	any.Paint(w, cx)
	var _ AnyElement = s.IntoAnyElement()
	var _ AnyElement = e.IntoAnyElement()

	var _, _ = KeystrokeParse("ctrl-a")
	RegisterAction(ActionData{
		Name: "test::Noop",
		Type: reflect.TypeFor[noop](),
		Build: func(value jsontext.Value) (Action, error) {
			return noop{}, nil
		},
	})

	var sc *Scene
	for batch := range sc.Batches() {
		_ = batch
	}

	RunTest(t, func(tc *TestRun) {
		var _ *TestAppContext = tc.Cx()
		var _ *TestAppContext = tc.NewContext()
		_ = tc.Rand().Uint64()
		var _ BackgroundExecutor = tc.BackgroundExecutor()
	}, Seed(1), Iterations(10), Retries(2), OnFailure(func() {}), Seeds(1, 2))

	opts := DefaultWindowOptions()
	opts.InactiveFrameInterval = Some(16 * time.Millisecond)
	var _ Option[time.Duration] = w.InactiveFrameInterval()
	w.SetInactiveFrameInterval(opts.InactiveFrameInterval)

	var img *RenderImage
	img.SetFrame(0, ImageFrame{})
	var _ error = w.UpdateImageFrame(img, 0)
	var _ error = w.UpdateImage(img)
	cx.UpdateImage(img, w)

	var atlas PlatformAtlas
	var _, _ = atlas.Update(AtlasKey{}, Size[DevicePixels]{}, nil)
	var atlasState *AtlasState[*HeadlessAtlasBackend]
	var _, _, _ = atlasState.Update(AtlasKey{}, Size[DevicePixels]{}, nil)
	var headlessAtlas *HeadlessAtlas
	var _, _ = headlessAtlas.Update(AtlasKey{}, Size[DevicePixels]{}, nil)

	var _ ElementStateDropper = nil
	w.DeferFrameDrop(func() {})
	var inputHandler *ElementInputHandler[counter]
	inputHandler.Release()
	var fallbackPrompt *FallbackPromptRenderer
	fallbackPrompt.Drop(cx)
	var testApp *TestApp
	testApp.Close()
	var testCx *TestAppContext
	testCx.Close()
	var visualTestCx *VisualTestAppContext
	visualTestCx.Close()

	var _ *Div = d.FocusTrap().FocusTrapWhen(true)
	var _ *Stateful[*Div] = s.
		FocusTrapOptions(FocusTrapOptions{Active: true, AutoFocus: true, RestoreFocus: true}).
		AriaModal(true).
		OnBoundsChanged(func(bounds Bounds[Pixels], window *Window, cx *App) {}).
		OnSizeChanged(func(size Size[Pixels], window *Window, cx *App) {})
	var _ int = w.WithFocusTrap(true, func(window *Window) int { return 0 })
	var _ TabStopOperation = TabStopOperationTrapStart{}
	var _ TabStopOperation = TabStopOperationTrapEnd{}

	var listState ListState
	listState = listState.WithEstimatedHeight(func(ix int) Pixels { return Px(24) })
	listState.SyncCount(10)
	listState.ScrollToItem(0, ScrollStrategyTop)
	listState.ScrollToItemWithOffset(0, ScrollStrategyTop, Px(8))
	listState.Release()
}

func TestContracts_MixinBinding(t *testing.T) {
	d := &Div{}
	BindStyled(&d.Styled, d)
	BindInteractive(&d.Interactive, d)
	BindInteractiveID(&d.InteractiveID, d)
	BindParent(&d.Parent, d)
	BindFluent(&d.Fluent, d)
	if d.Styled.self != d || d.Interactive.self != d || d.InteractiveID.self != d || d.Parent.self != d || d.Fluent.self != d {
		t.Fatal("mixins not bound to their element")
	}
	s := &Stateful[*Div]{element: d}
	BindStyled(&s.Styled, s)
	BindStatefulInteractive(&s.StatefulInteractive, s)
	if s.Styled.self != s || s.StatefulInteractive.self != s {
		t.Fatal("Stateful mixins not bound")
	}
}

func TestContracts_SealedInterfaces(t *testing.T) {
	ac := reflect.TypeFor[AppContext]()
	for i := range ac.NumMethod() {
		if m := ac.Method(i); m.IsExported() {
			t.Errorf("AppContext exposes exported primitive %s", m.Name)
		}
	}
	vc := reflect.TypeFor[VisualContext]()
	exported := 0
	for i := range vc.NumMethod() {
		if vc.Method(i).IsExported() {
			exported++
		}
	}
	if exported != 1 {
		t.Errorf("VisualContext has %d exported methods, want 1 (WindowHandle)", exported)
	}
	if reflect.TypeFor[Task[int]]() != reflect.TypeFor[scheduler.Task[int]]() {
		t.Error("Task is not an alias of scheduler.Task")
	}
	if reflect.TypeFor[Role]() != reflect.TypeFor[a11y.Role]() || reflect.TypeFor[AccessibleAction]() != reflect.TypeFor[a11y.Action]() {
		t.Error("a11y aliases differ from package a11y")
	}
	shared := reflect.TypeFor[AppRef]()
	if shared.Implements(ac) || shared.Implements(reflect.TypeFor[BorrowAppContext]()) {
		t.Error("AppRef, a shared borrow, implements a mutable context interface")
	}
	if shared.NumMethod() != 2 {
		t.Errorf("AppRef has %d methods, want 2 (Get, Release)", shared.NumMethod())
	}
	mut := reflect.TypeFor[AppRefMut]()
	if !mut.Implements(ac) || !mut.Implements(reflect.TypeFor[BorrowAppContext]()) {
		t.Error("AppRefMut does not reach the App mutably")
	}
}

func TestContracts_GPUSpecsJSON(t *testing.T) {
	specs := GPUSpecs{IsSoftwareEmulated: true, DeviceName: "llvmpipe", DriverName: "llvmpipe", DriverInfo: "Mesa"}
	got, err := json.Marshal(specs)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"is_software_emulated":true,"device_name":"llvmpipe","driver_name":"llvmpipe","driver_info":"Mesa"}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	var back GPUSpecs
	if err := json.Unmarshal(got, &back); err != nil {
		t.Fatal(err)
	}
	if back != specs {
		t.Fatalf("round trip: got %+v", back)
	}
}

func TestContracts_DocsFreshness(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("docs", "api-contracts.md"))
	if err != nil {
		t.Fatalf("read docs/api-contracts.md: %v", err)
	}
	idx := buildContractRootIndex(t, ".")
	if errs := verifyContractDoc(".", idx, string(data)); len(errs) > 0 {
		t.Fatalf("docs/api-contracts.md has stale references:\n%s", strings.Join(errs, "\n"))
	}

	t.Run("negative_deleted_file_and_missing_symbol", func(t *testing.T) {
		stale := "Stale file `stubs.go` and missing symbol `NonExistentRootSymbol` and `Window.MissingContractMethod`.\n"
		errs := verifyContractDoc(".", idx, stale)
		joined := strings.Join(errs, "\n")
		for _, want := range []string{"stubs.go", "NonExistentRootSymbol", "Window.MissingContractMethod"} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected error mentioning %q, got:\n%s", want, joined)
			}
		}
	})
}

type contractRootIndex struct {
	root        string
	decls       map[string]bool
	members     map[string]bool
	memberNames map[string]bool
	embeds      map[string][]string
	aliases     map[string][2]string
	pkgMembers  map[string]map[string]bool
}

func buildContractRootIndex(t *testing.T, dir string) *contractRootIndex {
	t.Helper()
	idx := &contractRootIndex{
		root:        dir,
		decls:       map[string]bool{},
		members:     map[string]bool{},
		memberNames: map[string]bool{},
		embeds:      map[string][]string{},
		aliases:     map[string][2]string{},
		pkgMembers:  map[string]map[string]bool{},
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil || len(d.Recv.List) == 0 {
					idx.decls[d.Name.Name] = true
					continue
				}
				recv := contractBaseName(d.Recv.List[0].Type)
				idx.members[recv+"."+d.Name.Name] = true
				idx.memberNames[d.Name.Name] = true
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch sp := spec.(type) {
					case *ast.TypeSpec:
						idx.decls[sp.Name.Name] = true
						if sp.Assign.IsValid() {
							if pkg, target, ok := contractSelectorTarget(sp.Type); ok {
								idx.aliases[sp.Name.Name] = [2]string{pkg, target}
							} else if bn := contractBaseName(sp.Type); bn != "" {
								idx.embeds[sp.Name.Name] = append(idx.embeds[sp.Name.Name], bn)
							}
							continue
						}
						switch ty := sp.Type.(type) {
						case *ast.StructType:
							for _, fld := range ty.Fields.List {
								if len(fld.Names) == 0 {
									if bn := contractBaseName(fld.Type); bn != "" {
										idx.embeds[sp.Name.Name] = append(idx.embeds[sp.Name.Name], bn)
									}
									continue
								}
								for _, n := range fld.Names {
									idx.members[sp.Name.Name+"."+n.Name] = true
									idx.memberNames[n.Name] = true
								}
							}
						case *ast.InterfaceType:
							for _, fld := range ty.Methods.List {
								if len(fld.Names) == 0 {
									if bn := contractBaseName(fld.Type); bn != "" {
										idx.embeds[sp.Name.Name] = append(idx.embeds[sp.Name.Name], bn)
									}
									continue
								}
								for _, n := range fld.Names {
									idx.members[sp.Name.Name+"."+n.Name] = true
									idx.memberNames[n.Name] = true
								}
							}
						}
					case *ast.ValueSpec:
						for _, n := range sp.Names {
							idx.decls[n.Name] = true
						}
					}
				}
			}
		}
	}
	return idx
}

func contractSelectorTarget(e ast.Expr) (string, string, bool) {
	switch t := e.(type) {
	case *ast.StarExpr:
		return contractSelectorTarget(t.X)
	case *ast.IndexExpr:
		return contractSelectorTarget(t.X)
	case *ast.IndexListExpr:
		return contractSelectorTarget(t.X)
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name, t.Sel.Name, true
		}
	}
	return "", "", false
}

func (idx *contractRootIndex) loadPkgMembers(pkg string) map[string]bool {
	if m, ok := idx.pkgMembers[pkg]; ok {
		return m
	}
	m := map[string]bool{}
	idx.pkgMembers[pkg] = m
	dir := filepath.Join(idx.root, pkg)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return m
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) == 0 {
				continue
			}
			m[contractBaseName(fd.Recv.List[0].Type)+"."+fd.Name.Name] = true
		}
	}
	return m
}

func (idx *contractRootIndex) hasMember(recv, member string) bool {
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(cur string) bool {
		if seen[cur] {
			return false
		}
		seen[cur] = true
		if idx.members[cur+"."+member] {
			return true
		}
		if alias, ok := idx.aliases[cur]; ok {
			if idx.loadPkgMembers(alias[0])[alias[1]+"."+member] {
				return true
			}
		}
		for _, emb := range idx.embeds[cur] {
			if walk(emb) {
				return true
			}
		}
		return false
	}
	return walk(recv)
}

func contractBaseName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return contractBaseName(t.X)
	case *ast.IndexExpr:
		return contractBaseName(t.X)
	case *ast.IndexListExpr:
		return contractBaseName(t.X)
	case *ast.ParenExpr:
		return contractBaseName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	}
	return ""
}

func verifyContractDoc(root string, idx *contractRootIndex, content string) []string {
	var errs []string
	lines := strings.Split(content, "\n")
	inFence := false
	upstreamCol := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		lineNo := i + 1
		if strings.HasPrefix(trimmed, "|") {
			cols := strings.Split(strings.Trim(trimmed, "|"), "|")
			isSep := true
			for _, c := range cols {
				if strings.Trim(c, "-: ") != "" {
					isSep = false
					break
				}
			}
			if isSep {
				continue
			}
			foundUpstream := -1
			for ci, c := range cols {
				if strings.EqualFold(strings.TrimSpace(c), "Upstream") {
					foundUpstream = ci
					break
				}
			}
			if foundUpstream >= 0 {
				upstreamCol = foundUpstream
				continue
			}
			for ci, c := range cols {
				if ci == upstreamCol {
					continue
				}
				errs = append(errs, verifyContractLine(root, idx, lineNo, c)...)
			}
			continue
		}
		upstreamCol = -1
		errs = append(errs, verifyContractLine(root, idx, lineNo, line)...)
	}
	return errs
}

func verifyContractLine(root string, idx *contractRootIndex, lineNo int, line string) []string {
	var errs []string
	offset := 0
	for offset < len(line) {
		relStart := strings.IndexByte(line[offset:], '`')
		if relStart < 0 {
			break
		}
		start := offset + relStart
		relEnd := strings.IndexByte(line[start+1:], '`')
		if relEnd < 0 {
			break
		}
		end := start + 1 + relEnd
		prefix := strings.ToLower(strings.TrimSpace(line[max(0, start-24):start]))
		isUpstream := strings.HasSuffix(prefix, "upstream") || strings.HasSuffix(prefix, "upstream's")
		span := strings.TrimSpace(line[start+1 : end])
		offset = end + 1
		if isUpstream || span == "" || span == ".go" {
			continue
		}
		if strings.HasSuffix(span, ".go") && !strings.ContainsAny(span, " \t()[]{}") {
			if strings.HasPrefix(span, "runtime/") {
				continue
			}
			p := filepath.Join(root, filepath.FromSlash(span))
			if strings.ContainsAny(span, "*?[") {
				if matches, err := filepath.Glob(p); err != nil || len(matches) == 0 {
					errs = append(errs, fmt.Sprintf("line %d: Go file pattern %q matches no files", lineNo, span))
				}
			} else if _, err := os.Stat(p); err != nil {
				errs = append(errs, fmt.Sprintf("line %d: Go file %q does not exist", lineNo, span))
			}
			continue
		}
		if strings.Contains(span, "*") && !strings.HasPrefix(span, "*") && !strings.HasPrefix(span, "(*") {
			continue
		}
		if strings.HasPrefix(span, "//") || strings.HasPrefix(span, "#[") || strings.HasPrefix(span, "&") || strings.HasPrefix(span, "-") {
			continue
		}
		if strings.Contains(span, "::") || strings.ContainsAny(span, "<>!\"'\\/") {
			continue
		}
		if strings.Contains(span, " ") && !strings.ContainsAny(span, "([") {
			continue
		}
		if strings.HasPrefix(span, "(") {
			closeIdx := strings.IndexByte(span, ')')
			if closeIdx <= 1 || closeIdx+1 >= len(span) || span[closeIdx+1] != '.' {
				continue
			}
			recv := strings.TrimPrefix(strings.TrimSpace(span[1:closeIdx]), "*")
			if bi := strings.IndexByte(recv, '['); bi >= 0 {
				recv = recv[:bi]
			}
			if !contractIsExported(recv) {
				continue
			}
			member := contractLeadingIdent(span[closeIdx+2:])
			if contractIsExported(member) {
				if !idx.decls[recv] || !idx.hasMember(recv, member) {
					errs = append(errs, fmt.Sprintf("line %d: symbol %q not found in package gpui", lineNo, span))
				}
			} else if !idx.decls[recv] {
				errs = append(errs, fmt.Sprintf("line %d: type %q not found in package gpui", lineNo, recv))
			}
			continue
		}
		trimmed := strings.TrimPrefix(span, "*")
		if dot := contractTopLevelDot(trimmed); dot > 0 {
			left := trimmed[:dot]
			if bi := strings.IndexByte(left, '['); bi >= 0 {
				left = left[:bi]
			}
			if !contractIsExported(left) {
				continue
			}
			right := contractLeadingIdent(trimmed[dot+1:])
			if contractIsExported(right) {
				if !idx.decls[left] || !idx.hasMember(left, right) {
					errs = append(errs, fmt.Sprintf("line %d: symbol %q not found in package gpui", lineNo, span))
				}
			} else if !idx.decls[left] {
				errs = append(errs, fmt.Sprintf("line %d: type %q not found in package gpui", lineNo, left))
			}
			continue
		}
		ident := contractLeadingIdent(trimmed)
		if !contractIsExported(ident) || len(ident) <= 2 || contractIsAllUpper(ident) {
			continue
		}
		after := trimmed[len(ident):]
		if after != "" && !strings.HasPrefix(after, "[") && !strings.HasPrefix(after, "(") && !strings.HasPrefix(after, "{") {
			continue
		}
		if contractNonRootIdents[ident] {
			continue
		}
		if !idx.decls[ident] && !idx.memberNames[ident] {
			errs = append(errs, fmt.Sprintf("line %d: symbol %q not found in package gpui", lineNo, span))
		}
	}
	return errs
}

var contractNonRootIdents = map[string]bool{
	"Abort":                      true,
	"AllocID":                    true,
	"CVImageBufferRef":           true,
	"CVPixelBufferRef":           true,
	"Default":                    true,
	"Destroy":                    true,
	"DeviceLost":                 true,
	"End":                        true,
	"FnOnce":                     true,
	"LeakDetector":               true,
	"None":                       true,
	"Option":                     true,
	"Recover":                    true,
	"Result":                     true,
	"Run":                        true,
	"SetSubpixelLayout":          true,
	"Some":                       true,
	"SpriteAtlas":                true,
	"SupportsDualSourceBlending": true,
	"Tab":                        true,
	"UpdateDrawableSize":         true,
	"UpdateTransparency":         true,
	"Uuid":                       true,
}

func contractTopLevelDot(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			if depth > 0 {
				depth--
			}
		case '.':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func contractLeadingIdent(s string) string {
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return ""
			}
		} else if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return s[:i]
		}
	}
	return s
}

func contractIsExported(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsUpper(r) {
				return false
			}
		} else if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func contractIsAllUpper(s string) bool {
	hasLetter := false
	for _, r := range s {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) {
			hasLetter = true
		}
	}
	return hasLetter
}
