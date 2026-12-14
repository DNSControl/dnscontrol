package commands

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/DNSControl/dnscontrol/v5/pkg/providers"

	tea "charm.land/bubbletea/v2"
)

func TestInitDocumentationLinks(t *testing.T) {
	for _, vendorURL := range []string{"", "https://api.example.test/docs"} {
		t.Run("vendor="+vendorURL, func(t *testing.T) {
			output := captureInitOutput(t)
			registered, _ := providers.GetDefinition(providerSyntaxTestType)
			def := *registered
			def.VendorAPIDocURL = vendorURL
			if _, _, err := askEntry(&stubAsker{t: t}, &def, "account"); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			got := string(data)
			if !strings.Contains(got, "DNSControl documentation: https://docs.dnscontrol.org/provider/test_provider_syntax\n") {
				t.Fatal("init did not display the derived documentation URL")
			}
			if vendorURL == "" {
				if strings.Contains(got, "Vendor API documentation:") {
					t.Fatal("init displayed an empty vendor documentation link")
				}
			} else if !strings.Contains(got, "Vendor API documentation: "+vendorURL+"\n") {
				t.Fatal("init did not display the vendor API documentation link")
			}
		})
	}
}

func TestFieldLabel(t *testing.T) {
	tests := []struct {
		name  string
		field providers.CredsField
		want  string
	}{
		{
			name:  "required field with label",
			field: providers.CredsField{Key: "apitoken", Label: "API Token", Required: true},
			want:  "API Token [apitoken] (required)",
		},
		{
			name:  "optional field without label",
			field: providers.CredsField{Key: "apitoken"},
			want:  "apitoken (optional)",
		},
		{
			name:  "label equal to key",
			field: providers.CredsField{Key: "username", Label: "Username"},
			want:  "Username (optional)",
		},
		{
			name:  "optional suffix in label",
			field: providers.CredsField{Key: "sandbox", Label: "Use sandbox (optional)"},
			want:  "Use sandbox [sandbox] (optional)",
		},
		{
			name:  "required suffix in label",
			field: providers.CredsField{Key: "apikey", Label: "API key (required)", Required: true},
			want:  "API key [apikey] (required)",
		},
		{
			name:  "yes/no field without suffix",
			field: providers.CredsField{Key: "sandbox", Label: "Use the sandbox API?", ConfirmValue: "1"},
			want:  "Use the sandbox API? [sandbox]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fieldLabel(tt.field); got != tt.want {
				t.Errorf("fieldLabel() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAskFieldConfirmValue(t *testing.T) {
	tests := []struct {
		name    string
		confirm bool
		want    string
	}{
		{name: "yes stores the confirm value", confirm: true, want: "1"},
		{name: "no leaves the field empty", confirm: false, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asker := &stubAsker{t: t, confirm: []bool{tt.confirm}}
			field := providers.CredsField{Key: "sandbox", Label: "Use the sandbox API?", ConfirmValue: "1"}
			got, err := askField(asker, field)
			if err != nil {
				t.Fatalf("askField() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("askField() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCollectFieldsConfirmValueNo(t *testing.T) {
	asker := &stubAsker{t: t, confirm: []bool{false}}
	meta := &providers.Definition{
		CredFields: []providers.CredsField{
			{Key: "sandbox", Label: "Use the sandbox API?", ConfirmValue: "1"},
		},
	}
	got, err := collectFields(asker, meta)
	if err != nil {
		t.Fatalf("collectFields() error = %v", err)
	}
	if _, found := got["sandbox"]; found {
		t.Errorf("collectFields() wrote sandbox = %q, want the key left out", got["sandbox"])
	}
}

func TestCollectFieldsHideFromInit(t *testing.T) {
	meta := &providers.Definition{CredFields: []providers.CredsField{
		{Key: "integration-setting", Required: true, HideFromInit: true},
	}}
	got, err := collectFields(&stubAsker{t: t}, meta)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("hidden field appeared in init output: %v", got)
	}
}

// runeKey builds a KeyPressMsg for a printable sequence like "y" or " ".
func runeKey(s string) tea.KeyPressMsg {
	key := tea.KeyPressMsg{Text: s}
	if runes := []rune(s); len(runes) == 1 {
		key.Code = runes[0]
	}
	return key
}

func TestConfirmModelAnswers(t *testing.T) {
	tests := []struct {
		name       string
		defaultYes bool
		key        tea.KeyPressMsg
		wantAnswer bool
	}{
		{name: "lowercase yes", defaultYes: false, key: runeKey("y"), wantAnswer: true},
		{name: "uppercase yes", defaultYes: false, key: runeKey("Y"), wantAnswer: true},
		{name: "lowercase no", defaultYes: true, key: runeKey("n"), wantAnswer: false},
		{name: "uppercase no", defaultYes: true, key: runeKey("N"), wantAnswer: false},
		{name: "enter accepts yes default", defaultYes: true, key: tea.KeyPressMsg{Code: tea.KeyEnter}, wantAnswer: true},
		{name: "enter accepts no default", defaultYes: false, key: tea.KeyPressMsg{Code: tea.KeyEnter}, wantAnswer: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			final, cmd := confirmModel{message: "continue?", defaultYes: tt.defaultYes}.Update(tt.key)
			m := final.(confirmModel)
			if !m.done {
				t.Fatal("confirm model did not finish on a valid key")
			}
			if m.answer != tt.wantAnswer {
				t.Errorf("answer = %v, want %v", m.answer, tt.wantAnswer)
			}
			if cmd == nil {
				t.Error("confirm model did not leave the prompt after answering")
			}
		})
	}
}

func TestConfirmModelAborts(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEsc}, {Code: 'c', Mod: tea.ModCtrl}} {
		final, _ := confirmModel{message: "continue?"}.Update(key)
		if !final.(confirmModel).aborted {
			t.Errorf("key %q did not abort the prompt", key.String())
		}
	}
}

func TestSelectModelStartsAtDefaultAndNavigates(t *testing.T) {
	options := []string{"alpha", "beta", "gamma"}
	m := newSelectModel("pick one", "", options, "beta")
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1 for the default option", m.cursor)
	}
	final, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = final.(selectModel)
	if m.cursor != 2 {
		t.Fatalf("cursor = %d after down, want 2", m.cursor)
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = final.(selectModel)
	if m.cursor != 1 {
		t.Fatalf("cursor = %d after up, want 1", m.cursor)
	}
	if m.done || m.aborted {
		t.Fatal("navigation keys must not finish or abort the prompt")
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = final.(selectModel)
	if !m.done {
		t.Fatal("enter must finish the prompt")
	}
}

func TestSelectModelKeepsCursorInWindow(t *testing.T) {
	options := make([]string, promptPageSize+5)
	for i := range options {
		options[i] = fmt.Sprintf("option-%d", i)
	}
	m := newSelectModel("pick one", "", options, "option-0")
	for i := 0; i < len(options)-1; i++ {
		final, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m = final.(selectModel)
	}
	if m.cursor != len(options)-1 {
		t.Fatalf("cursor = %d, want %d", m.cursor, len(options)-1)
	}
	if m.offset != len(options)-promptPageSize {
		t.Fatalf("offset = %d, want %d", m.offset, len(options)-promptPageSize)
	}
}

func TestSelectModelAlwaysActiveFilter(t *testing.T) {
	options := []string{"alpha", "amplify", "beth", "gamma"}
	m := newSelectModel("pick one", "", options, "alpha")
	final, _ := m.Update(runeKey("am"))
	m = final.(selectModel)
	if want := []int{1, 3}; !slices.Equal(m.visible, want) {
		t.Fatalf("visible = %v, want %v", m.visible, want)
	}
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", m.cursor)
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = final.(selectModel)
	if !m.done {
		t.Fatal("enter must finish the prompt on a matching option")
	}
	if got := m.options[m.visible[m.cursor]]; got != "amplify" {
		t.Errorf("answer = %q, want %q", got, "amplify")
	}
}

func TestSelectModelArrowsNavigateMatches(t *testing.T) {
	options := []string{"abc", "abd", "zeta"}
	m := newSelectModel("pick one", "", options, "zeta")
	if m.cursor != 2 {
		t.Fatalf("cursor = %d, want the default option", m.cursor)
	}
	final, _ := m.Update(runeKey("ab"))
	m = final.(selectModel)
	if len(m.visible) != 2 {
		t.Fatalf("visible = %v, want two matches", m.visible)
	}
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want the last match after filtering", m.cursor)
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = final.(selectModel)
	if m.cursor != 0 {
		t.Fatalf("cursor = %d after up, want 0", m.cursor)
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = final.(selectModel)
	if got := m.options[m.visible[m.cursor]]; got != "abc" {
		t.Errorf("answer = %q, want %q", got, "abc")
	}
}

func TestSelectModelFilterEditing(t *testing.T) {
	options := []string{"alpha", "amplify", "beth"}
	m := newSelectModel("pick one", "", options, "")
	final, _ := m.Update(runeKey("lp"))
	m = final.(selectModel)
	if len(m.visible) != 1 {
		t.Fatalf("visible = %v, want one match", m.visible)
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	m = final.(selectModel)
	if m.filter != "l" {
		t.Fatalf("filter = %q after backspace, want %q", m.filter, "l")
	}
	if len(m.visible) != 2 {
		t.Fatalf("visible = %v, want two matches", m.visible)
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m = final.(selectModel)
	if m.filter != "" || len(m.visible) != len(options) {
		t.Fatalf("ctrl+u must clear the filter (filter=%q, visible=%v)", m.filter, m.visible)
	}
}

func TestSelectModelEnterWithoutMatchesKeepsPrompting(t *testing.T) {
	m := newSelectModel("pick one", "", []string{"alpha"}, "alpha")
	final, _ := m.Update(runeKey("zzz"))
	m = final.(selectModel)
	if len(m.visible) != 0 {
		t.Fatalf("visible = %v, want no matches", m.visible)
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = final.(selectModel)
	if m.done {
		t.Fatal("enter must be ignored when no option matches")
	}
	for range 3 {
		final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		m = final.(selectModel)
	}
	if len(m.visible) != 1 {
		t.Fatalf("visible = %v, want the option back after clearing the filter", m.visible)
	}
}

func TestMultiSelectModelTogglesAndConfirms(t *testing.T) {
	m := newMultiSelectModel("pick zones", "", []string{"zone-a", "zone-b", "zone-c"})
	final, _ := m.Update(runeKey(" "))
	m = final.(multiSelectModel)
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = final.(multiSelectModel)
	final, _ = m.Update(runeKey(" "))
	m = final.(multiSelectModel)
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = final.(multiSelectModel)
	if !m.done {
		t.Fatal("enter must finish the prompt")
	}
	if got := strings.Join(m.answers(), ","); got != "zone-a,zone-b" {
		t.Errorf("answers = %q, want %q", got, "zone-a,zone-b")
	}
}

func TestMultiSelectModelToggleAll(t *testing.T) {
	m := newMultiSelectModel("pick zones", "", []string{"zone-a", "zone-b"})
	final, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m = final.(multiSelectModel)
	if got := m.answers(); len(got) != 2 {
		t.Errorf("answers = %v, want all options selected", got)
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = final.(multiSelectModel)
	if got := m.answers(); len(got) != 0 {
		t.Errorf("answers = %v, want nothing selected", got)
	}
}

func TestMultiSelectModelFiltersVisibleOptions(t *testing.T) {
	options := []string{"zone-a", "zone-b", "other"}
	m := newMultiSelectModel("pick zones", "", options)
	final, _ := m.Update(runeKey("zone-"))
	m = final.(multiSelectModel)
	if want := []int{0, 1}; !slices.Equal(m.visible, want) {
		t.Fatalf("visible = %v, want %v", m.visible, want)
	}
	final, _ = m.Update(runeKey(" "))
	m = final.(multiSelectModel)
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = final.(multiSelectModel)
	final, _ = m.Update(runeKey(" "))
	m = final.(multiSelectModel)
	if got := strings.Join(m.answers(), ","); got != "zone-a,zone-b" {
		t.Errorf("answers = %q, want %q", got, "zone-a,zone-b")
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = final.(multiSelectModel)
	if !m.done {
		t.Fatal("enter must finish the prompt")
	}
}

func TestMultiSelectModelRightSelectsVisibleOnly(t *testing.T) {
	options := []string{"zone-a", "zone-b", "other"}
	m := newMultiSelectModel("pick zones", "", options)
	final, _ := m.Update(runeKey("zone-"))
	m = final.(multiSelectModel)
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m = final.(multiSelectModel)
	if got := strings.Join(m.answers(), ","); got != "zone-a,zone-b" {
		t.Errorf("answers = %q, want %q", got, "zone-a,zone-b")
	}
	final, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = final.(multiSelectModel)
	if got := m.answers(); len(got) != 0 {
		t.Errorf("answers = %v, want nothing selected", got)
	}
}

func TestInputModelFallsBackToDefault(t *testing.T) {
	final, _ := newInputModel("domain", "", "example.com", false).Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := final.(inputModel).value; got != "example.com" {
		t.Errorf("value = %q, want the default %q", got, "example.com")
	}
}

func TestInputModelReturnsTypedValue(t *testing.T) {
	m := newInputModel("domain", "", "example.com", false)
	m.input.SetValue("typed.example.com")
	final, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := final.(inputModel).value; got != "typed.example.com" {
		t.Errorf("value = %q, want %q", got, "typed.example.com")
	}
}

func TestSecretMasksAnswer(t *testing.T) {
	tests := []struct {
		name   string
		value  string
		secret bool
		want   string
	}{
		{name: "masks secrets", value: "hunter2", secret: true, want: "*******"},
		{name: "keeps visible values", value: "hunter2", secret: false, want: "hunter2"},
		{name: "shows empty answers", value: "", secret: false, want: "(empty)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := maskedAnswer(tt.value, tt.secret); got != tt.want {
				t.Errorf("maskedAnswer(%q, %v) = %q, want %q", tt.value, tt.secret, got, tt.want)
			}
		})
	}
}

func TestMultilineModelSubmitsOnCtrlD(t *testing.T) {
	m := newMultilineModel("private key", "")
	m.input.SetValue("-----BEGIN-----\nline one\nline two")
	final, _ := m.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	m = final.(multilineModel)
	if !m.done {
		t.Fatal("ctrl+d must finish the prompt")
	}
	if want := "-----BEGIN-----\nline one\nline two"; m.value != want {
		t.Errorf("value = %q, want %q", m.value, want)
	}
}

func TestMultilineModelAborts(t *testing.T) {
	final, _ := newMultilineModel("private key", "").Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if !final.(multilineModel).aborted {
		t.Fatal("esc must abort the prompt")
	}
}
