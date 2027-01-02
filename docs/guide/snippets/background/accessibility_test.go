package background

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/gpuiutil"
)

const dupA11yChildEnv = "GPUI_BACKGROUND_DUP_A11Y_CHILD"

type duplicateTextView struct {
	todos []gpui.SharedString
}

func (v *duplicateTextView) Render(_ *gpui.Window, _ *gpui.Context[duplicateTextView]) gpui.IntoElement {
	var todoDivs []gpui.IntoElement
	for _, todo := range v.todos {
		todoDivs = append(todoDivs, gpui.TextMacro(todo))
	}
	return gpui.NewDiv().
		ID("todo-list").
		Role(a11y.RoleDocument).
		Children(todoDivs...)
}

func TestAccessibility_DuplicateTextMacroIDsPanicInDebug(t *testing.T) {
	if gpuiutil.DebugAssertions && os.Getenv(dupA11yChildEnv) != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestAccessibility_DuplicateTextMacroIDsPanicInDebug$")
		cmd.Env = append(os.Environ(), dupA11yChildEnv+"=1", "GPUI_LEAK_DETECTION=on")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("duplicate TextMacro panic subprocess failed: %v\n%s", err, out)
		}
		return
	}

	gpui.RunTest(t, func(tc *gpui.TestRun) {
		todos := []gpui.SharedString{"eat lunch", "drink water", "go to gym"}
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[duplicateTextView]) *duplicateTextView {
			return &duplicateTextView{todos: todos}
		})
		defer view.Release()

		var recovered any
		func() {
			defer func() {
				recovered = recover()
			}()
			vcx.ActivateA11y()
		}()

		if gpuiutil.DebugAssertions {
			if recovered == nil {
				t.Fatal("expected panic on duplicate TextMacro IDs in debug build")
			}
			msg := fmt.Sprint(recovered)
			if !strings.Contains(msg, "Duplicate a11y node id") {
				t.Fatalf("panic = %q, want substring %q", msg, "Duplicate a11y node id")
			}
			return
		}

		if recovered != nil {
			t.Fatalf("unexpected panic in release build: %v", recovered)
		}
		update, ok := vcx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("expected an a11y tree update in release build")
		}
		labels := 0
		for _, pair := range update.Nodes {
			if pair.Node.Role() == a11y.RoleLabel {
				labels++
			}
		}
		if labels >= len(todos) {
			t.Fatalf("label nodes = %d, expected duplicate nodes to be dropped (< %d)", labels, len(todos))
		}
	})
}

type uniqueTextView struct {
	todos      []gpui.SharedString
	wrapInDivs bool
}

func (v *uniqueTextView) Render(_ *gpui.Window, _ *gpui.Context[uniqueTextView]) gpui.IntoElement {
	var todoDivs []gpui.IntoElement
	for index, todo := range v.todos {
		if v.wrapInDivs {
			todoDivs = append(todoDivs, gpui.NewDiv().ID(index).Child(gpui.TextMacro(todo)))
		} else {
			todoDivs = append(todoDivs, gpui.TextMacro(todo).WithID(gpui.NewElementID(index)))
		}
	}
	return gpui.NewDiv().
		ID("todo-list").
		Role(a11y.RoleDocument).
		Children(todoDivs...)
}

func TestAccessibility_UniqueTextMacroIDs(t *testing.T) {
	todos := []gpui.SharedString{"eat lunch", "drink water", "go to gym"}
	for _, tcCase := range []struct {
		name       string
		wrapInDivs bool
	}{
		{name: "WithID", wrapInDivs: false},
		{name: "WrappedInDivWithID", wrapInDivs: true},
	} {
		t.Run(tcCase.name, func(t *testing.T) {
			gpui.RunTest(t, func(tc *gpui.TestRun) {
				view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[uniqueTextView]) *uniqueTextView {
					return &uniqueTextView{todos: todos, wrapInDivs: tcCase.wrapInDivs}
				})
				defer view.Release()

				vcx.ActivateA11y()
				update, ok := vcx.LastA11yTreeUpdate()
				if !ok {
					t.Fatal("expected an a11y tree update")
				}

				seen := make(map[string]bool)
				for _, pair := range update.Nodes {
					if val, ok := pair.Node.Value(); ok {
						seen[val] = true
					}
					if label, ok := pair.Node.Label(); ok {
						seen[label] = true
					}
				}
				for _, todo := range todos {
					if !seen[string(todo)] {
						t.Fatalf("missing a11y text node for %q in %v", todo, seen)
					}
				}
			})
		})
	}
}

type syntheticChildrenView struct {
	text string
}

func (v *syntheticChildrenView) Render(_ *gpui.Window, _ *gpui.Context[syntheticChildrenView]) gpui.IntoElement {
	return gpui.NewDiv().
		ID("synthetic-host").
		Role(a11y.RoleTextInput).
		A11ySyntheticChildren(func(builder *gpui.A11ySubtreeBuilder) {
			run := a11y.NewNode(a11y.RoleTextRun)
			run.SetValue(v.text)
			lengths := make([]uint8, 0, len(v.text))
			for _, r := range v.text {
				lengths = append(lengths, uint8(utf8.RuneLen(r)))
			}
			run.SetCharacterLengths(lengths)
			builder.PushChild(builder.SyntheticNodeID(0), run)
		})
}

func TestAccessibility_DivSyntheticChildrenRequiresID(t *testing.T) {
	gpui.RunTest(t, func(tc *gpui.TestRun) {
		view, vcx := tc.Cx().AddWindowView(func(_ *gpui.Window, _ *gpui.Context[syntheticChildrenView]) *syntheticChildrenView {
			return &syntheticChildrenView{text: "hello"}
		})
		defer view.Release()

		vcx.ActivateA11y()
		update, ok := vcx.LastA11yTreeUpdate()
		if !ok {
			t.Fatal("expected an a11y tree update")
		}

		found := false
		for _, pair := range update.Nodes {
			if pair.Node.Role() == a11y.RoleTextRun {
				if val, ok := pair.Node.Value(); ok && val == "hello" {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("expected synthetic RoleTextRun child with value \"hello\" in a11y tree")
		}
	})
}
