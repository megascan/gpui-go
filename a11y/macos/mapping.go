package macos

import (
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

type roleKind uint8

const (
	roleConst roleKind = iota
	roleLiteral
)

type roleSpec struct {
	kind roleKind
	name string
}

func roleForNode(node consumer.Node) roleSpec {
	role := node.Role()
	switch role {
	case a11y.RoleUnknown:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleTextRun:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleCell, a11y.RoleGridCell:
		return roleSpec{kind: roleConst, name: "NSAccessibilityCellRole"}
	case a11y.RoleLabel:
		return roleSpec{kind: roleConst, name: "NSAccessibilityStaticTextRole"}
	case a11y.RoleImage:
		return roleSpec{kind: roleConst, name: "NSAccessibilityImageRole"}
	case a11y.RoleLink:
		return roleSpec{kind: roleConst, name: "NSAccessibilityLinkRole"}
	case a11y.RoleRow:
		return roleSpec{kind: roleConst, name: "NSAccessibilityRowRole"}
	case a11y.RoleListItem:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleListMarker:
		return roleSpec{kind: roleLiteral, name: "AXListMarker"}
	case a11y.RoleTreeItem:
		return roleSpec{kind: roleConst, name: "NSAccessibilityRowRole"}
	case a11y.RoleListBoxOption:
		return roleSpec{kind: roleConst, name: "NSAccessibilityStaticTextRole"}
	case a11y.RoleMenuItem:
		return roleSpec{kind: roleConst, name: "NSAccessibilityMenuItemRole"}
	case a11y.RoleMenuListOption:
		return roleSpec{kind: roleConst, name: "NSAccessibilityMenuItemRole"}
	case a11y.RoleParagraph:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleGenericContainer:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleCheckBox:
		return roleSpec{kind: roleConst, name: "NSAccessibilityCheckBoxRole"}
	case a11y.RoleRadioButton:
		return roleSpec{kind: roleConst, name: "NSAccessibilityRadioButtonRole"}
	case a11y.RoleTextInput, a11y.RoleSearchInput, a11y.RoleEmailInput, a11y.RoleNumberInput, a11y.RolePasswordInput, a11y.RolePhoneNumberInput, a11y.RoleUrlInput:
		return roleSpec{kind: roleConst, name: "NSAccessibilityTextFieldRole"}
	case a11y.RoleButton:
		if _, ok := node.Toggled(); ok {
			return roleSpec{kind: roleConst, name: "NSAccessibilityCheckBoxRole"}
		}
		return roleSpec{kind: roleConst, name: "NSAccessibilityButtonRole"}
	case a11y.RoleDefaultButton:
		return roleSpec{kind: roleConst, name: "NSAccessibilityButtonRole"}
	case a11y.RolePane:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleRowHeader:
		return roleSpec{kind: roleConst, name: "NSAccessibilityCellRole"}
	case a11y.RoleColumnHeader:
		return roleSpec{kind: roleConst, name: "NSAccessibilityCellRole"}
	case a11y.RoleRowGroup:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleList:
		return roleSpec{kind: roleConst, name: "NSAccessibilityListRole"}
	case a11y.RoleTable:
		return roleSpec{kind: roleConst, name: "NSAccessibilityTableRole"}
	case a11y.RoleLayoutTableCell:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleLayoutTableRow:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleLayoutTable:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleSwitch:
		return roleSpec{kind: roleConst, name: "NSAccessibilityCheckBoxRole"}
	case a11y.RoleMenu:
		return roleSpec{kind: roleConst, name: "NSAccessibilityMenuRole"}
	case a11y.RoleMultilineTextInput:
		return roleSpec{kind: roleConst, name: "NSAccessibilityTextAreaRole"}
	case a11y.RoleDateInput, a11y.RoleDateTimeInput, a11y.RoleWeekInput, a11y.RoleMonthInput:
		return roleSpec{kind: roleLiteral, name: "AXDateField"}
	case a11y.RoleTimeInput:
		return roleSpec{kind: roleLiteral, name: "AXTimeField"}
	case a11y.RoleAbbr:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleAlert:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleAlertDialog:
		return roleSpec{kind: roleConst, name: "NSAccessibilityWindowRole"}
	case a11y.RoleApplication:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleArticle:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleAudio:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleBanner:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleBlockquote:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleCanvas:
		return roleSpec{kind: roleConst, name: "NSAccessibilityImageRole"}
	case a11y.RoleCaption:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleCaret:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleCode:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleColorWell:
		return roleSpec{kind: roleConst, name: "NSAccessibilityColorWellRole"}
	case a11y.RoleComboBox:
		return roleSpec{kind: roleConst, name: "NSAccessibilityPopUpButtonRole"}
	case a11y.RoleEditableComboBox:
		return roleSpec{kind: roleConst, name: "NSAccessibilityComboBoxRole"}
	case a11y.RoleComplementary:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleComment:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleContentDeletion:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleContentInsertion:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleContentInfo:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDefinition:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDescriptionList:
		return roleSpec{kind: roleConst, name: "NSAccessibilityListRole"}
	case a11y.RoleDetails:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDialog:
		return roleSpec{kind: roleConst, name: "NSAccessibilityWindowRole"}
	case a11y.RoleDisclosureTriangle:
		return roleSpec{kind: roleConst, name: "NSAccessibilityButtonRole"}
	case a11y.RoleDocument:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleEmbeddedObject:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleEmphasis:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleFeed:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleFigureCaption:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleFigure:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleFooter:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleForm:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleGrid:
		return roleSpec{kind: roleConst, name: "NSAccessibilityTableRole"}
	case a11y.RoleGroup:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleHeader:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleHeading:
		return roleSpec{kind: roleLiteral, name: "AXHeading"}
	case a11y.RoleIframe:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleIframePresentational:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleImeCandidate:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleKeyboard:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleLegend:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleLineBreak:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleListBox:
		return roleSpec{kind: roleConst, name: "NSAccessibilityListRole"}
	case a11y.RoleLog:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleMain:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleMark:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleMarquee:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleMath:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleMenuBar:
		return roleSpec{kind: roleConst, name: "NSAccessibilityMenuBarRole"}
	case a11y.RoleMenuItemCheckBox:
		return roleSpec{kind: roleConst, name: "NSAccessibilityMenuItemRole"}
	case a11y.RoleMenuItemRadio:
		return roleSpec{kind: roleConst, name: "NSAccessibilityMenuItemRole"}
	case a11y.RoleMenuListPopup:
		return roleSpec{kind: roleConst, name: "NSAccessibilityMenuRole"}
	case a11y.RoleMeter:
		return roleSpec{kind: roleConst, name: "NSAccessibilityLevelIndicatorRole"}
	case a11y.RoleNavigation:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleNote:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RolePluginObject:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleProgressIndicator:
		return roleSpec{kind: roleConst, name: "NSAccessibilityProgressIndicatorRole"}
	case a11y.RoleRadioGroup:
		return roleSpec{kind: roleConst, name: "NSAccessibilityRadioGroupRole"}
	case a11y.RoleRegion:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleRootWebArea:
		return roleSpec{kind: roleLiteral, name: "AXWebArea"}
	case a11y.RoleRuby:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleRubyAnnotation:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleScrollBar:
		return roleSpec{kind: roleConst, name: "NSAccessibilityScrollBarRole"}
	case a11y.RoleScrollView:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleSearch:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleSection:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleSectionFooter:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleSectionHeader:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleSlider:
		return roleSpec{kind: roleConst, name: "NSAccessibilitySliderRole"}
	case a11y.RoleSpinButton:
		return roleSpec{kind: roleConst, name: "NSAccessibilityIncrementorRole"}
	case a11y.RoleSplitter:
		return roleSpec{kind: roleConst, name: "NSAccessibilitySplitterRole"}
	case a11y.RoleStatus:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleStrong:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleSuggestion:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleSvgRoot:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleTab:
		return roleSpec{kind: roleConst, name: "NSAccessibilityRadioButtonRole"}
	case a11y.RoleTabList:
		return roleSpec{kind: roleConst, name: "NSAccessibilityTabGroupRole"}
	case a11y.RoleTabPanel:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleTerm:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleTime:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleTimer:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleTitleBar:
		return roleSpec{kind: roleConst, name: "NSAccessibilityStaticTextRole"}
	case a11y.RoleToolbar:
		return roleSpec{kind: roleConst, name: "NSAccessibilityToolbarRole"}
	case a11y.RoleTooltip:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleTree:
		return roleSpec{kind: roleConst, name: "NSAccessibilityOutlineRole"}
	case a11y.RoleTreeGrid:
		return roleSpec{kind: roleConst, name: "NSAccessibilityTableRole"}
	case a11y.RoleVideo:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleWebView:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleWindow:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RolePdfActionableHighlight:
		return roleSpec{kind: roleConst, name: "NSAccessibilityButtonRole"}
	case a11y.RolePdfRoot:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleGraphicsDocument:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleGraphicsObject:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleGraphicsSymbol:
		return roleSpec{kind: roleConst, name: "NSAccessibilityImageRole"}
	case a11y.RoleDocAbstract:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocAcknowledgements:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocAfterword:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocAppendix:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocBackLink:
		return roleSpec{kind: roleConst, name: "NSAccessibilityLinkRole"}
	case a11y.RoleDocBiblioEntry:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocBibliography:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocBiblioRef:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocChapter:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocColophon:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocConclusion:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocCover:
		return roleSpec{kind: roleConst, name: "NSAccessibilityImageRole"}
	case a11y.RoleDocCredit:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocCredits:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocDedication:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocEndnote:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocEndnotes:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocEpigraph:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocEpilogue:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocErrata:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocExample:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocFootnote:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocForeword:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocGlossary:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocGlossRef:
		return roleSpec{kind: roleConst, name: "NSAccessibilityLinkRole"}
	case a11y.RoleDocIndex:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocIntroduction:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocNoteRef:
		return roleSpec{kind: roleConst, name: "NSAccessibilityLinkRole"}
	case a11y.RoleDocNotice:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocPageBreak:
		return roleSpec{kind: roleConst, name: "NSAccessibilitySplitterRole"}
	case a11y.RoleDocPageFooter:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocPageHeader:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocPageList:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocPart:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocPreface:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocPrologue:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocPullquote:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocQna:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocSubtitle:
		return roleSpec{kind: roleLiteral, name: "AXHeading"}
	case a11y.RoleDocTip:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleDocToc:
		return roleSpec{kind: roleConst, name: "NSAccessibilityGroupRole"}
	case a11y.RoleListGrid:
		return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
	case a11y.RoleTerminal:
		return roleSpec{kind: roleConst, name: "NSAccessibilityTextAreaRole"}
	}
	return roleSpec{kind: roleConst, name: "NSAccessibilityUnknownRole"}
}

func isHeadingRole(role a11y.Role) bool {
	return role == a11y.RoleHeading || role == a11y.RoleDocSubtitle
}

type valueKind uint8

const (
	valueNone valueKind = iota
	valueBool
	valueInteger
	valueNumber
	valueString
)

// Value is the value a node exposes through accessibilityValue.
type Value struct {
	kind    valueKind
	bool    bool
	integer int
	number  float64
	string  string
}

func (v Value) isSome() bool {
	return v.kind != valueNone
}

type nodeWrapper struct {
	node *consumer.Node
}

func (w nodeWrapper) isRoot() bool {
	return w.node.IsRoot()
}

func (w nodeWrapper) title() (string, bool) {
	if w.isRoot() && w.node.Role() == a11y.RoleWindow {
		return "", false
	}
	return w.node.Label()
}

func (w nodeWrapper) description() (string, bool) {
	return w.node.Description()
}

func (w nodeWrapper) placeholder() (string, bool) {
	return w.node.Placeholder()
}

func (w nodeWrapper) value() Value {
	if toggled, ok := w.node.Toggled(); ok {
		switch toggled {
		case a11y.ToggledFalse:
			return Value{kind: valueInteger, integer: 0}
		case a11y.ToggledTrue:
			return Value{kind: valueInteger, integer: 1}
		case a11y.ToggledMixed:
			return Value{kind: valueInteger, integer: 2}
		}
	}
	if w.node.Role() == a11y.RoleTab {
		selected, _ := w.node.IsSelected()
		return Value{kind: valueBool, bool: selected}
	}
	if isHeadingRole(w.node.Role()) {
		if level, ok := w.node.Level(); ok && level > 0 {
			return Value{kind: valueInteger, integer: level}
		}
	}
	if value, ok := w.node.Value(); ok {
		return Value{kind: valueString, string: value}
	}
	if value, ok := w.node.NumericValue(); ok {
		return Value{kind: valueNumber, number: value}
	}
	return Value{}
}

func (w nodeWrapper) isExpanded() (bool, bool) {
	return w.node.Data().IsExpanded()
}

func (w nodeWrapper) isDisclosed() (bool, bool) {
	if w.node.Role() != a11y.RoleTreeItem {
		return false, false
	}
	return w.node.Data().IsExpanded()
}

func (w nodeWrapper) disclosureLevel() (int, bool) {
	if w.node.Role() != a11y.RoleTreeItem {
		return 0, false
	}
	level, ok := w.node.Level()
	if !ok {
		return 0, false
	}
	if level > 1 {
		return level - 1, true
	}
	return 0, true
}

func (w nodeWrapper) supportsTextRanges() bool {
	return w.node.SupportsTextRanges()
}

func (w nodeWrapper) rawTextSelection() (a11y.TextSelection, bool) {
	return w.node.RawTextSelection()
}

func (w nodeWrapper) isContainerWithSelectableChildren() bool {
	return w.node.IsContainerWithSelectableChildren() && w.node.Role() != a11y.RoleTabList
}

func (w nodeWrapper) isItemLike() bool {
	return w.node.IsItemLike() && w.node.Role() != a11y.RoleTab
}

func isSelectorAllowedMatch(node *consumer.Node, match func(string) bool) bool {
	is := func(names ...string) bool {
		for _, name := range names {
			if match(name) {
				return true
			}
		}
		return false
	}
	if is("setAccessibilityFocused:") {
		return node.IsFocusable(filter)
	}
	if is("accessibilityPerformPress") {
		return node.IsClickable(filter)
	}
	if is("accessibilityPerformIncrement") {
		return node.SupportsIncrement(filter)
	}
	if is("accessibilityPerformDecrement") {
		return node.SupportsDecrement(filter)
	}
	if is("accessibilityNumberOfCharacters",
		"accessibilitySelectedText",
		"accessibilitySelectedTextRange",
		"accessibilityInsertionPointLineNumber",
		"accessibilityRangeForLine:",
		"accessibilityRangeForPosition:",
		"accessibilityStringForRange:",
		"accessibilityAttributedStringForRange:",
		"accessibilityFrameForRange:",
		"accessibilityLineForIndex:",
		"accessibilityRangeForIndex:",
		"accessibilityStyleRangeForIndex:",
		"setAccessibilitySelectedTextRange:") {
		return node.SupportsTextRanges()
	}
	if is("setAccessibilityValue:") {
		return (node.SupportsTextRanges() && !node.IsReadOnly()) || node.SupportsAction(a11y.ActionSetValue, filter)
	}
	if is("isAccessibilitySelected") {
		return nodeWrapper{node}.isItemLike()
	}
	if is("isAccessibilityExpanded") {
		_, ok := (nodeWrapper{node}).isExpanded()
		return ok
	}
	if is("isAccessibilityDisclosed") {
		_, ok := (nodeWrapper{node}).isDisclosed()
		return ok
	}
	if is("accessibilityDisclosureLevel") {
		_, ok := (nodeWrapper{node}).disclosureLevel()
		return ok
	}
	if is("accessibilityRows", "accessibilitySelectedRows") {
		return nodeWrapper{node}.isContainerWithSelectableChildren()
	}
	if is("setAccessibilitySelected:", "accessibilityPerformPick") {
		return node.IsClickable(filter) && nodeWrapper{node}.isItemLike() && node.IsSelectable()
	}
	if is("accessibilityTabs") {
		return node.Role() == a11y.RoleTabList
	}
	if is("isAccessibilityModal") {
		return node.IsDialog()
	}
	if is("accessibilityAttributeValue:") {
		return node.HasBrailleLabel() || node.HasBrailleRoleDescription()
	}
	if is("accessibilityURL") {
		return node.SupportsURL()
	}
	return is("accessibilityParent",
		"accessibilityChildren",
		"accessibilityChildrenInNavigationOrder",
		"accessibilitySelectedChildren",
		"accessibilityFrame",
		"accessibilityRole",
		"accessibilitySubrole",
		"isAccessibilityEnabled",
		"accessibilityWindow",
		"accessibilityTopLevelUIElement",
		"accessibilityLinkedUIElements",
		"accessibilityRoleDescription",
		"accessibilityIdentifier",
		"accessibilityTitle",
		"accessibilityHelp",
		"accessibilityPlaceholderValue",
		"accessibilityValue",
		"accessibilityMinValue",
		"accessibilityMaxValue",
		"isAccessibilityRequired",
		"accessibilityOrientation",
		"isAccessibilityElement",
		"isAccessibilityFocused",
		"accessibilityNotifiesWhenDestroyed",
		"isAccessibilitySelectorAllowed:",
		"accessibilityActionNames",
		"accessibilityPerformAction:")
}

func isSelectorAllowed(node *consumer.Node, name string) bool {
	return isSelectorAllowedMatch(node, func(candidate string) bool {
		return candidate == name
	})
}
