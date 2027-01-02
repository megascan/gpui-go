package ios

import (
	"fmt"
	"strconv"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

// Trait is a platform-independent bitmask mirroring UIAccessibilityTraits.
type Trait uint64

const (
	// TraitNone indicates no accessibility traits.
	TraitNone Trait = 0
	// TraitButton indicates a button control.
	TraitButton Trait = 1 << 0
	// TraitLink indicates a hyperlink.
	TraitLink Trait = 1 << 1
	// TraitImage indicates an image.
	TraitImage Trait = 1 << 2
	// TraitSelected indicates a selected item.
	TraitSelected Trait = 1 << 3
	// TraitStaticText indicates static non-editable text.
	TraitStaticText Trait = 1 << 6
	// TraitNotEnabled indicates a disabled control.
	TraitNotEnabled Trait = 1 << 8
	// TraitUpdatesFrequently indicates an element whose value updates frequently.
	TraitUpdatesFrequently Trait = 1 << 9
	// TraitSearchField indicates a search text field.
	TraitSearchField Trait = 1 << 10
	// TraitAdjustable indicates an element that supports increment and decrement.
	TraitAdjustable Trait = 1 << 12
	// TraitTabBar indicates a tab bar container.
	TraitTabBar Trait = 1 << 15
	// TraitHeader indicates a section heading.
	TraitHeader Trait = 1 << 16
)

// Contains reports whether every bit in other is set in t.
func (t Trait) Contains(other Trait) bool {
	return t&other == other
}

// TraitsForNode maps a consumer.Node's role, state, and supported actions to iOS accessibility traits.
func TraitsForNode(node *consumer.Node) Trait {
	var traits Trait
	switch node.Role() {
	case a11y.RoleButton,
		a11y.RoleDefaultButton,
		a11y.RoleCheckBox,
		a11y.RoleSwitch,
		a11y.RoleRadioButton,
		a11y.RoleDisclosureTriangle,
		a11y.RoleComboBox,
		a11y.RoleColorWell,
		a11y.RoleMenuItem,
		a11y.RoleMenuItemCheckBox,
		a11y.RoleMenuItemRadio,
		a11y.RoleTab:
		traits |= TraitButton
	case a11y.RoleLink,
		a11y.RoleDocBackLink,
		a11y.RoleDocBiblioRef,
		a11y.RoleDocGlossRef,
		a11y.RoleDocNoteRef:
		traits |= TraitLink
	case a11y.RoleImage,
		a11y.RoleSvgRoot,
		a11y.RoleCanvas,
		a11y.RoleFigure,
		a11y.RoleGraphicsObject,
		a11y.RoleGraphicsSymbol:
		traits |= TraitImage
	case a11y.RoleHeading,
		a11y.RoleSectionHeader,
		a11y.RoleColumnHeader,
		a11y.RoleRowHeader,
		a11y.RoleTitleBar:
		traits |= TraitHeader
	case a11y.RoleLabel,
		a11y.RoleParagraph,
		a11y.RoleCode,
		a11y.RoleCaption,
		a11y.RoleStatus,
		a11y.RoleAlert,
		a11y.RoleTooltip,
		a11y.RoleNote,
		a11y.RoleTerm,
		a11y.RoleDefinition,
		a11y.RoleTime:
		traits |= TraitStaticText
	case a11y.RoleSearchInput:
		traits |= TraitSearchField
	case a11y.RoleSlider,
		a11y.RoleSpinButton:
		traits |= TraitAdjustable
	case a11y.RoleProgressIndicator,
		a11y.RoleMeter,
		a11y.RoleTimer,
		a11y.RoleMarquee:
		traits |= TraitUpdatesFrequently
	case a11y.RoleTabList:
		traits |= TraitTabBar
	}

	if node.SupportsIncrement(filter) || node.SupportsDecrement(filter) {
		traits |= TraitAdjustable
	}

	if selected, ok := node.IsSelected(); ok && selected {
		traits |= TraitSelected
	}

	if node.IsDisabled() {
		traits |= TraitNotEnabled
	}

	if node.Live() != a11y.LiveOff {
		traits |= TraitUpdatesFrequently
	}

	return traits
}

// LabelForNode computes the UIKit accessibilityLabel for node.
func LabelForNode(node *consumer.Node) string {
	if label, ok := node.Label(); ok && label != "" {
		return label
	}
	if node.Role() == a11y.RoleLabel {
		if value, ok := node.Value(); ok && value != "" {
			return value
		}
	}
	if placeholder, ok := node.Placeholder(); ok && placeholder != "" {
		return placeholder
	}
	return ""
}

// ValueForNode computes the UIKit accessibilityValue for node.
func ValueForNode(node *consumer.Node) string {
	if toggled, ok := node.Toggled(); ok {
		switch toggled {
		case a11y.ToggledTrue:
			return "on"
		case a11y.ToggledFalse:
			return "off"
		case a11y.ToggledMixed:
			return "mixed"
		}
	}
	if expanded, ok := node.Data().IsExpanded(); ok {
		if expanded {
			return "expanded"
		}
		return "collapsed"
	}
	if node.Role() == a11y.RoleLabel {
		return ""
	}
	if value, ok := node.Value(); ok && value != "" {
		return value
	}
	if num, ok := node.NumericValue(); ok {
		if minVal, hasMin := node.MinNumericValue(); hasMin {
			if maxVal, hasMax := node.MaxNumericValue(); hasMax && maxVal > minVal {
				pct := ((num - minVal) / (maxVal - minVal)) * 100
				return fmt.Sprintf("%.0f%%", pct)
			}
		}
		return strconv.FormatFloat(num, 'f', -1, 64)
	}
	if node.IsTextInput() {
		if placeholder, ok := node.Placeholder(); ok && placeholder != "" {
			return placeholder
		}
	}
	return ""
}

// HintForNode computes the UIKit accessibilityHint for node.
func HintForNode(node *consumer.Node) string {
	if desc, ok := node.Description(); ok && desc != "" {
		return desc
	}
	if roleDesc, ok := node.RoleDescription(); ok && roleDesc != "" {
		return roleDesc
	}
	return ""
}
