//go:build windows

package windows

import (
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
	"github.com/megascan/gpui-go/gpuiutil"
	"github.com/megascan/gpui-go/internal/win/com"
)

type securityLogWriter func([]byte) (int, error)

func (f securityLogWriter) Write(p []byte) (int, error) { return f(p) }

func captureSecurityLogs(t *testing.T) *[]string {
	t.Helper()
	var mu sync.Mutex
	var lines []string
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(securityLogWriter(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, string(p))
		return len(p), nil
	}), nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &lines
}

func TestSecurity_SEC043_NodeWrappersRecoverPanics(t *testing.T) {
	logs := captureSecurityLogs(t)
	obj := com.NewObject(&platformNode{}, platformNodeVtables()...)
	defer obj.Release()
	this := obj.Interface(platformNodeSimple)

	sentinel := this
	hr := outInterface(&sentinel, func(*platformNode) (*com.IUnknown, error) {
		panic("sec043 outInterface boom")
	}, this)
	if hr != com.E_UNEXPECTED.Uintptr() {
		t.Fatalf("outInterface hr = %#x, want E_UNEXPECTED (%#x)", hr, com.E_UNEXPECTED.Uintptr())
	}
	if sentinel != nil {
		t.Fatalf("outInterface left non-nil out = %v", sentinel)
	}

	val := int32(42)
	hr = outValue(&val, func(*platformNode) (int32, error) {
		panic("sec043 outValue boom")
	}, this)
	if hr != com.E_UNEXPECTED.Uintptr() {
		t.Fatalf("outValue hr = %#x, want E_UNEXPECTED", hr)
	}
	if val != 0 {
		t.Fatalf("outValue left non-zero out = %d", val)
	}

	flag := int32(1)
	hr = outBool(&flag, func(*platformNode) (bool, error) {
		panic("sec043 outBool boom")
	}, this)
	if hr != com.E_UNEXPECTED.Uintptr() {
		t.Fatalf("outBool hr = %#x, want E_UNEXPECTED", hr)
	}
	if flag != 0 {
		t.Fatalf("outBool left non-zero out = %d", flag)
	}

	hr = noOut(func(*platformNode) error {
		panic("sec043 noOut boom")
	}, this)
	if hr != com.E_UNEXPECTED.Uintptr() {
		t.Fatalf("noOut hr = %#x, want E_UNEXPECTED", hr)
	}

	joined := strings.Join(*logs, "\n")
	for _, needle := range []string{"sec043 outInterface boom", "sec043 outValue boom", "sec043 outBool boom", "sec043 noOut boom"} {
		if !strings.Contains(joined, needle) {
			t.Errorf("logs missing panic record %q", needle)
		}
	}
}

func TestSecurity_SEC043_RangeWrappersRecoverPanics(t *testing.T) {
	logs := captureSecurityLogs(t)
	obj := com.NewObject(&platformRange{}, platformRangeVtable())
	defer obj.Release()
	this := obj.Interface(0)

	val := int32(99)
	hr := rangeOut(&val, func(*platformRange) (int32, error) {
		panic("sec043 rangeOut boom")
	}, this)
	if hr != com.E_UNEXPECTED.Uintptr() {
		t.Fatalf("rangeOut hr = %#x, want E_UNEXPECTED", hr)
	}
	if val != 0 {
		t.Fatalf("rangeOut left non-zero out = %d", val)
	}

	hr = rangeNoOut(func(*platformRange) error {
		panic("sec043 rangeNoOut boom")
	}, this)
	if hr != com.E_UNEXPECTED.Uintptr() {
		t.Fatalf("rangeNoOut hr = %#x, want E_UNEXPECTED", hr)
	}

	joined := strings.Join(*logs, "\n")
	for _, needle := range []string{"sec043 rangeOut boom", "sec043 rangeNoOut boom"} {
		if !strings.Contains(joined, needle) {
			t.Errorf("logs missing panic record %q", needle)
		}
	}
}

func TestSecurity_SEC043_LocateNodeMissingReturnsElementNotAvailable(t *testing.T) {
	root := a11y.NewNode(a11y.RoleWindow)
	tree := consumer.NewTree(a11y.TreeUpdate{
		Nodes:  []a11y.NodeEntry{{ID: 1, Node: root}},
		Tree:   gpuiutil.Some(a11y.NewTree(1)),
		TreeID: a11y.TreeIDRoot(),
		Focus:  1,
	}, true)
	_, _, err := locateNode(tree, consumer.NodeID{})
	if err == nil {
		t.Fatal("locateNode on missing id returned nil error")
	}
	if com.HRESULTFromError(err) != com.HRESULT(uiaEElementNotAvailable) {
		t.Fatalf("locateNode err HR = %#x, want UIA_E_ELEMENTNOTAVAILABLE (%#x)", uint32(com.HRESULTFromError(err)), uiaEElementNotAvailable)
	}
}
