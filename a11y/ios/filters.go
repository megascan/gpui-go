package ios

import (
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

func filter(node *consumer.Node) consumer.FilterResult {
	return consumer.CommonFilter(node)
}

func isCompositeControl(node *consumer.Node) bool {
	if node.IsTextInput() {
		return true
	}
	switch node.Role() {
	case a11y.RoleButton,
		a11y.RoleDefaultButton,
		a11y.RoleCheckBox,
		a11y.RoleSwitch,
		a11y.RoleRadioButton,
		a11y.RoleLink,
		a11y.RoleTab,
		a11y.RoleMenuItem,
		a11y.RoleMenuItemCheckBox,
		a11y.RoleMenuItemRadio,
		a11y.RoleSlider,
		a11y.RoleComboBox,
		a11y.RoleProgressIndicator,
		a11y.RoleMeter:
		return true
	}
	return false
}

func isStructuralContainerRole(role a11y.Role) bool {
	switch role {
	case a11y.RoleWindow,
		a11y.RoleRootWebArea,
		a11y.RolePane,
		a11y.RoleGenericContainer,
		a11y.RoleGroup,
		a11y.RoleRegion,
		a11y.RoleMain,
		a11y.RoleNavigation,
		a11y.RoleForm,
		a11y.RoleList,
		a11y.RoleListBox,
		a11y.RoleListGrid,
		a11y.RoleTable,
		a11y.RoleLayoutTable,
		a11y.RoleLayoutTableRow,
		a11y.RoleLayoutTableCell,
		a11y.RoleRow,
		a11y.RoleRowGroup,
		a11y.RoleGrid,
		a11y.RoleTree,
		a11y.RoleTreeGrid,
		a11y.RoleToolbar,
		a11y.RoleTabList,
		a11y.RoleTabPanel,
		a11y.RoleScrollView,
		a11y.RoleMenu,
		a11y.RoleMenuBar,
		a11y.RoleMenuListPopup,
		a11y.RoleRadioGroup,
		a11y.RoleSection,
		a11y.RoleArticle,
		a11y.RoleBanner,
		a11y.RoleComplementary,
		a11y.RoleContentInfo,
		a11y.RoleFooter,
		a11y.RoleHeader,
		a11y.RoleDialog,
		a11y.RoleAlertDialog,
		a11y.RoleDocument,
		a11y.RoleApplication:
		return true
	}
	return false
}

// IsAccessibilityElement reports whether node should be exposed as a UIAccessibilityElement.
func IsAccessibilityElement(node *consumer.Node) bool {
	if filter(node) != consumer.FilterResultInclude {
		return false
	}
	role := node.Role()
	if role == a11y.RoleWindow || role == a11y.RoleRootWebArea || role == a11y.RolePane {
		return false
	}
	if isCompositeControl(node) {
		return true
	}
	if isStructuralContainerRole(role) {
		for range node.FilteredChildren(filter).All() {
			return false
		}
		return node.HasLabel() || node.HasValue() || node.HasDescription() || node.IsFocused()
	}
	return true
}

// CollectAccessibilityElements returns the ordered consumer.NodeIDs exposed by a container view
// in depth-first traversal order.
func CollectAccessibilityElements(state *consumer.State) []consumer.NodeID {
	if state == nil {
		return nil
	}
	root := state.Root()
	var out []consumer.NodeID
	var walk func(node consumer.Node)
	walk = func(node consumer.Node) {
		if IsAccessibilityElement(&node) {
			out = append(out, node.ID())
			if isCompositeControl(&node) {
				return
			}
		}
		for child := range node.FilteredChildren(filter).All() {
			walk(child)
		}
	}
	walk(root)
	return out
}
