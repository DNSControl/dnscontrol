package commands

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/DNSControl/dnscontrol/v5/pkg/providers"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Asker is the minimal set of interactive prompts used by `dnscontrol
// init`. Tests provide a stub implementation to drive the flow
// deterministically.
type Asker interface {
	// Select asks the user to pick one value from a list. The default is
	// suggested and returned when the user accepts without typing.
	Select(message, help string, options []string, defaultOption string) (string, error)
	// MultiSelect asks the user to pick zero or more values from a list.
	MultiSelect(message, help string, options []string) ([]string, error)
	// Input asks for a free form string.
	Input(message, help, defaultValue string) (string, error)
	// Secret asks for a string and masks the input.
	Secret(message, help string) (string, error)
	// Multiline asks for a value that may span multiple lines (for
	// example a PEM encoded private key).
	Multiline(message, help string) (string, error)
	// Confirm asks a yes/no question.
	Confirm(message, help string, defaultValue bool) (bool, error)
}

// bubbleAsker is the default Asker backed by charm.land/bubbletea/v2.
type bubbleAsker struct{}

// selectModel is the bubbletea model for Asker.Select. Filtering is always
// active: printable keys append to the filter text and visible holds the
// indexes of the matching options.
type selectModel struct {
	message string
	help    string
	options []string
	visible []int
	filter  string
	cursor  int
	offset  int
	done    bool
	aborted bool
}

// multiSelectModel is the bubbletea model for Asker.MultiSelect. Filtering
// is always active: printable keys append to the filter text and visible
// holds the indexes of the matching options. selected is keyed by index in
// options so toggles survive filtering.
type multiSelectModel struct {
	message  string
	help     string
	options  []string
	visible  []int
	selected []bool
	filter   string
	cursor   int
	offset   int
	done     bool
	aborted  bool
}

// confirmModel is the bubbletea model for Asker.Confirm.
type confirmModel struct {
	message    string
	help       string
	defaultYes bool
	answer     bool
	done       bool
	aborted    bool
}

// inputModel is the bubbletea model for Asker.Input and Asker.Secret.
type inputModel struct {
	message      string
	help         string
	defaultValue string
	input        textinput.Model
	secret       bool
	value        string
	done         bool
	aborted      bool
}

// multilineModel is the bubbletea model for Asker.Multiline.
type multilineModel struct {
	message string
	help    string
	input   textarea.Model
	value   string
	done    bool
	aborted bool
}

// promptPageSize limits how many choices a Select or MultiSelect shows at
// once so long provider or zone lists stay manageable.
const promptPageSize = 15

var (
	promptMarkStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	questionStyle   = lipgloss.NewStyle().Bold(true)
	helpStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	choiceStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	filterStyle     = lipgloss.NewStyle().Bold(true)
	answerStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	markedStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	unmarkedStyle   = lipgloss.NewStyle().Bold(true)
	whiteStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
	abortStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9"))

	// errInitAborted is returned when the user aborts the init flow.
	errInitAborted = errors.New("init aborted by user")
)

// promptHeader renders the question line plus the optional help line.
func promptHeader(message, help string) string {
	header := promptMarkStyle.Render("?") + " " + questionStyle.Render(message)
	if help != "" {
		header += "\n  " + helpStyle.Render(help)
	}
	return header
}

// promptFilterHeader renders the question line plus the optional help line
// with the live filter text appended to the question.
func promptFilterHeader(message, help, filter string) string {
	header := promptMarkStyle.Render("?") + " " + questionStyle.Render(message)
	if filter != "" {
		header += " " + filterStyle.Render(filter)
	}
	if help != "" {
		header += "\n  " + helpStyle.Render(help)
	}
	return header
}

// filterChoices returns the indexes of the options that contain filter,
// ignoring case. An empty filter matches every option.
func filterChoices(filter string, options []string) []int {
	visible := make([]int, 0, len(options))
	needle := strings.ToLower(filter)
	for i, option := range options {
		if needle == "" || strings.Contains(strings.ToLower(option), needle) {
			visible = append(visible, i)
		}
	}
	return visible
}

// filterRunes returns the text a printable key press adds to a filter.
// Non-printing keys add nothing.
func filterRunes(key tea.KeyPressMsg) string {
	if key.Mod.Contains(tea.ModCtrl) || key.Mod.Contains(tea.ModAlt) {
		return ""
	}
	return key.Text
}

// trimFilter drops the last character from the filter text.
func trimFilter(filter string) string {
	runes := []rune(filter)
	if len(runes) == 0 {
		return filter
	}
	return string(runes[:len(runes)-1])
}

// promptFooter renders the key hints shown below a prompt.
func promptFooter(hints string) string {
	return helpStyle.Render(hints)
}

// promptSummary renders the settled line left on screen after a prompt is
// answered.
func promptSummary(message, answer string) string {
	return promptMarkStyle.Render("?") + " " + questionStyle.Render(message) + " " + answerStyle.Render(answer)
}

// promptAborted renders the line left on screen when the user cancels a
// prompt.
func promptAborted(message string) string {
	return abortStyle.Render("x") + " " + questionStyle.Render(message) + " " + helpStyle.Render("(cancelled)")
}

// runPrompt runs a single prompt to completion and returns the final model.
func runPrompt(m tea.Model) (tea.Model, error) {
	final, err := tea.NewProgram(m).Run()
	if err != nil {
		return nil, err
	}
	return final, nil
}

// newSelectModel builds a Select model with the cursor on defaultOption when
// it is one of the options.
func newSelectModel(message, help string, options []string, defaultOption string) selectModel {
	m := selectModel{message: message, help: help, options: options}
	m.visible = filterChoices(m.filter, m.options)
	if idx := slices.Index(options, defaultOption); idx >= 0 {
		m.cursor = idx
	}
	m.scrollIntoView()
	return m
}

// Init implements tea.Model.
func (m selectModel) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model. Typing is always active: printable keys
// append to the filter and the arrows navigate the matching options.
func (m selectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "ctrl+c", "esc":
		m.aborted = true
		return m, tea.Quit
	case "up", "ctrl+p":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "ctrl+n":
		if m.cursor < len(m.visible)-1 {
			m.cursor++
		}
	case "home", "pgup":
		if len(m.visible) > 0 {
			m.cursor = 0
		}
	case "end", "pgdown":
		if len(m.visible) > 0 {
			m.cursor = len(m.visible) - 1
		}
	case "backspace", "ctrl+h":
		m.setFilter(trimFilter(m.filter))
	case "ctrl+w", "ctrl+u":
		m.setFilter("")
	case "enter":
		if len(m.visible) > 0 {
			m.done = true
			return m, tea.Quit
		}
	default:
		if runes := filterRunes(key); runes != "" {
			m.setFilter(m.filter + runes)
		}
	}
	m.scrollIntoView()
	return m, nil
}

// View implements tea.Model.
func (m selectModel) View() tea.View {
	if m.aborted {
		return tea.NewView(promptAborted(m.message))
	}
	if m.done {
		return tea.NewView(promptSummary(m.message, m.options[m.visible[m.cursor]]))
	}
	var b strings.Builder
	b.WriteString(promptFilterHeader(m.message, m.help, m.filter))
	end := min(m.offset+promptPageSize, len(m.visible))
	for i := m.offset; i < end; i++ {
		b.WriteString("\n")
		option := m.options[m.visible[i]]
		if i == m.cursor {
			b.WriteString(choiceStyle.Render("> " + option))
			continue
		}
		b.WriteString("  ")
		b.WriteString(option)
	}
	b.WriteString("\n")
	b.WriteString(promptFooter("type to filter, up/down move, enter selects, esc cancels"))
	return tea.NewView(b.String())
}

// scrollIntoView keeps the cursor inside the visible window of options.
func (m *selectModel) scrollIntoView() {
	if len(m.visible) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+promptPageSize {
		m.offset = m.cursor - promptPageSize + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// setFilter replaces the filter text, recomputes the matching options and
// restarts the visible window at the top of the matches.
func (m *selectModel) setFilter(filter string) {
	if filter == m.filter {
		return
	}
	m.filter = filter
	m.visible = filterChoices(filter, m.options)
	m.cursor = min(m.cursor, len(m.visible)-1)
	m.cursor = max(m.cursor, 0)
	m.offset = 0
}

// newMultiSelectModel builds a MultiSelect model with nothing selected.
func newMultiSelectModel(message, help string, options []string) multiSelectModel {
	return multiSelectModel{
		message:  message,
		help:     help,
		options:  options,
		visible:  filterChoices("", options),
		selected: make([]bool, len(options)),
	}
}

// Init implements tea.Model.
func (m multiSelectModel) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model. Typing is always active: printable keys
// append to the filter and the arrows navigate the matching options.
func (m multiSelectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "ctrl+c", "esc":
		m.aborted = true
		return m, tea.Quit
	case "up", "ctrl+p":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "ctrl+n":
		if m.cursor < len(m.visible)-1 {
			m.cursor++
		}
	case "home", "pgup":
		if len(m.visible) > 0 {
			m.cursor = 0
		}
	case "end", "pgdown":
		if len(m.visible) > 0 {
			m.cursor = len(m.visible) - 1
		}
	case "space":
		if m.cursor < len(m.visible) {
			index := m.visible[m.cursor]
			m.selected[index] = !m.selected[index]
		}
	case "right":
		for _, index := range m.visible {
			m.selected[index] = true
		}
	case "left":
		for _, index := range m.visible {
			m.selected[index] = false
		}
	case "backspace", "ctrl+h":
		m.setFilter(trimFilter(m.filter))
	case "ctrl+w", "ctrl+u":
		m.setFilter("")
	case "enter":
		m.done = true
		return m, tea.Quit
	default:
		if runes := filterRunes(key); runes != "" {
			m.setFilter(m.filter + runes)
		}
	}
	m.scrollIntoView()
	return m, nil
}

// View implements tea.Model.
func (m multiSelectModel) View() tea.View {
	if m.aborted {
		return tea.NewView(promptAborted(m.message))
	}
	if m.done {
		answers := m.answers()
		if len(answers) == 0 {
			return tea.NewView(promptSummary(m.message, "(none)"))
		}
		return tea.NewView(promptSummary(m.message, strings.Join(answers, ", ")))
	}
	var b strings.Builder
	b.WriteString(promptFilterHeader(m.message, m.help, m.filter))
	end := min(m.offset+promptPageSize, len(m.visible))
	for i := m.offset; i < end; i++ {
		b.WriteString("\n")
		if i == m.cursor {
			b.WriteString(choiceStyle.Render("> "))
		} else {
			b.WriteString("  ")
		}
		index := m.visible[i]
		if m.selected[index] {
			b.WriteString(markedStyle.Render("[x] "))
		} else {
			b.WriteString(unmarkedStyle.Render("[ ] "))
		}
		b.WriteString(m.options[index])
	}
	b.WriteString("\n")
	b.WriteString(promptFooter("type to filter, up/down move, space toggles, right all, left none, enter confirms, esc cancels"))
	return tea.NewView(b.String())
}

// answers returns the selected options in list order.
func (m multiSelectModel) answers() []string {
	var answers []string
	for i, selected := range m.selected {
		if selected {
			answers = append(answers, m.options[i])
		}
	}
	return answers
}

// scrollIntoView keeps the cursor inside the visible window of options.
func (m *multiSelectModel) scrollIntoView() {
	if len(m.visible) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+promptPageSize {
		m.offset = m.cursor - promptPageSize + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

// setFilter replaces the filter text, recomputes the matching options and
// restarts the visible window at the top of the matches.
func (m *multiSelectModel) setFilter(filter string) {
	if filter == m.filter {
		return
	}
	m.filter = filter
	m.visible = filterChoices(filter, m.options)
	m.cursor = min(m.cursor, len(m.visible)-1)
	m.cursor = max(m.cursor, 0)
	m.offset = 0
}

// Init implements tea.Model.
func (m confirmModel) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m confirmModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "ctrl+c", "esc":
		m.aborted = true
		return m, tea.Quit
	case "y", "Y":
		m.answer = true
		m.done = true
		return m, tea.Quit
	case "n", "N":
		m.answer = false
		m.done = true
		return m, tea.Quit
	case "enter":
		m.answer = m.defaultYes
		m.done = true
		return m, tea.Quit
	}
	return m, nil
}

// View implements tea.Model.
func (m confirmModel) View() tea.View {
	if m.aborted {
		return tea.NewView(promptAborted(m.message))
	}
	if m.done {
		answer := "No"
		if m.answer {
			answer = "Yes"
		}
		return tea.NewView(promptSummary(m.message, answer))
	}
	choices := "(y/N)"
	if m.defaultYes {
		choices = "(Y/n)"
	}
	return tea.NewView(promptHeader(m.message, m.help) + " " + whiteStyle.Render(choices))
}

// newInputModel builds an Input or Secret model.
func newInputModel(message, help, defaultValue string, secret bool) inputModel {
	input := textinput.New()
	input.Focus()
	if secret {
		input.EchoMode = textinput.EchoPassword
	} else {
		input.Placeholder = defaultValue
		styles := input.Styles()
		styles.Focused.Placeholder = whiteStyle
		styles.Blurred.Placeholder = whiteStyle
		input.SetStyles(styles)
	}
	return inputModel{
		message:      message,
		help:         help,
		defaultValue: defaultValue,
		input:        input,
		secret:       secret,
	}
}

// Init implements tea.Model.
func (m inputModel) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m inputModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "ctrl+c", "esc":
			m.aborted = true
			return m, tea.Quit
		case "enter":
			m.value = m.input.Value()
			if m.value == "" && !m.secret {
				m.value = m.defaultValue
			}
			m.done = true
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// View implements tea.Model.
func (m inputModel) View() tea.View {
	if m.aborted {
		return tea.NewView(promptAborted(m.message))
	}
	if m.done {
		return tea.NewView(promptSummary(m.message, maskedAnswer(m.value, m.secret)))
	}
	return tea.NewView(promptHeader(m.message, m.help) + "\n" + m.input.View() +
		"\n" + promptFooter("enter confirms, esc cancels"))
}

// maskedAnswer hides secret values from the settled prompt line.
func maskedAnswer(value string, secret bool) string {
	if value == "" {
		return "(empty)"
	}
	if secret {
		return strings.Repeat("*", len([]rune(value)))
	}
	return value
}

// newMultilineModel builds a Multiline model backed by a text area.
func newMultilineModel(message, help string) multilineModel {
	input := textarea.New()
	input.ShowLineNumbers = false
	input.CharLimit = 0
	input.Focus()
	input.SetWidth(80)
	input.SetHeight(10)
	return multilineModel{message: message, help: help, input: input}
}

// Init implements tea.Model.
func (m multilineModel) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m multilineModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		width := max(min(msg.Width-4, 100), 20)
		height := max(min(msg.Height-8, 20), 5)
		m.input.SetWidth(width)
		m.input.SetHeight(height)
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.aborted = true
			return m, tea.Quit
		case "ctrl+d":
			m.value = m.input.Value()
			m.done = true
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// View implements tea.Model.
func (m multilineModel) View() tea.View {
	if m.aborted {
		return tea.NewView(promptAborted(m.message))
	}
	if m.done {
		lines := strings.Count(m.value, "\n") + 1
		return tea.NewView(promptSummary(m.message, fmt.Sprintf("%d line(s)", lines)))
	}
	return tea.NewView(promptHeader(m.message, m.help) + "\n" + m.input.View() +
		"\n" + promptFooter("enter inserts a newline, ctrl+d confirms, esc cancels"))
}

// Select implements Asker.
func (bubbleAsker) Select(message, help string, options []string, defaultOption string) (string, error) {
	if len(options) == 0 {
		return "", errors.New("no options to choose from")
	}
	final, err := runPrompt(newSelectModel(message, help, options, defaultOption))
	if err != nil {
		return "", err
	}
	m := final.(selectModel)
	if m.aborted {
		return "", errInitAborted
	}
	return m.options[m.visible[m.cursor]], nil
}

// MultiSelect implements Asker.
func (bubbleAsker) MultiSelect(message, help string, options []string) ([]string, error) {
	if len(options) == 0 {
		return nil, nil
	}
	final, err := runPrompt(newMultiSelectModel(message, help, options))
	if err != nil {
		return nil, err
	}
	m := final.(multiSelectModel)
	if m.aborted {
		return nil, errInitAborted
	}
	return m.answers(), nil
}

// Input implements Asker.
func (bubbleAsker) Input(message, help, defaultValue string) (string, error) {
	final, err := runPrompt(newInputModel(message, help, defaultValue, false))
	if err != nil {
		return "", err
	}
	m := final.(inputModel)
	if m.aborted {
		return "", errInitAborted
	}
	return m.value, nil
}

// Secret implements Asker.
func (bubbleAsker) Secret(message, help string) (string, error) {
	final, err := runPrompt(newInputModel(message, help, "", true))
	if err != nil {
		return "", err
	}
	m := final.(inputModel)
	if m.aborted {
		return "", errInitAborted
	}
	return m.value, nil
}

// Multiline implements Asker.
func (bubbleAsker) Multiline(message, help string) (string, error) {
	final, err := runPrompt(newMultilineModel(message, help))
	if err != nil {
		return "", err
	}
	m := final.(multilineModel)
	if m.aborted {
		return "", errInitAborted
	}
	return m.value, nil
}

// Confirm implements Asker.
func (bubbleAsker) Confirm(message, help string, defaultValue bool) (bool, error) {
	final, err := runPrompt(confirmModel{message: message, help: help, defaultYes: defaultValue})
	if err != nil {
		return false, err
	}
	m := final.(confirmModel)
	if m.aborted {
		return false, errInitAborted
	}
	return m.answer, nil
}

// askField prompts for a single CredsField and returns the value the user
// entered, respecting Required, Secret, Default and Choices.
func askField(asker Asker, field providers.CredsField) (string, error) {
	defaultValue := field.Default
	if field.EnvVar != "" {
		if envValue := os.Getenv(field.EnvVar); envValue != "" {
			defaultValue = envValue
		}
	}

	label := fieldLabel(field)

	for {
		var (
			value string
			err   error
		)
		switch {
		case field.ConfirmValue != "":
			var confirmed bool
			confirmed, err = asker.Confirm(label, field.Help, defaultValue == field.ConfirmValue)
			if confirmed {
				value = field.ConfirmValue
			}
		case len(field.Choices) > 0:
			value, err = asker.Select(label, field.Help, field.Choices, defaultValue)
		case field.Multiline:
			value, err = asker.Multiline(label, field.Help)
		case field.Secret:
			value, err = asker.Secret(label, field.Help)
		default:
			value, err = asker.Input(label, field.Help, defaultValue)
		}
		if err != nil {
			return "", err
		}
		value = strings.TrimSpace(value)
		if value == "" && field.Required {
			fmt.Fprintln(os.Stderr, "A value is required.")
			continue
		}
		if field.Validator != nil && value != "" {
			if err := field.Validator(value); err != nil {
				fmt.Fprintln(os.Stderr, err.Error())
				continue
			}
		}
		return value, nil
	}
}

func fieldLabel(field providers.CredsField) string {
	label := strings.TrimSuffix(field.Label, "(optional)")
	label = strings.TrimSpace(strings.TrimSuffix(label, "(required)"))
	if label == "" {
		label = field.Key
	} else if !strings.EqualFold(label, field.Key) {
		label += " [" + field.Key + "]"
	}
	if field.ConfirmValue != "" {
		return label
	}
	if field.Required {
		return label + " (required)"
	}
	return label + " (optional)"
}

// openPortalHint prints documentation, the credential portal, and provider notes
// before prompting for credentials.
func openPortalHint(_ Asker, meta *providers.Definition) error {
	if meta.DocsURL == "" && meta.VendorAPIDocURL == "" && meta.PortalURL == "" && meta.Notes == "" {
		return nil
	}
	fmt.Println()
	if meta.DocsURL != "" {
		fmt.Printf("DNSControl documentation: %s\n", meta.DocsURL)
	}
	if meta.VendorAPIDocURL != "" {
		fmt.Printf("Vendor API documentation: %s\n", meta.VendorAPIDocURL)
	}
	if meta.PortalURL != "" {
		fmt.Printf("API settings for %s: %s\n", displayName(meta.TypeName), meta.PortalURL)
	}
	if meta.Notes != "" {
		fmt.Println(meta.Notes)
	}
	return nil
}

// collectFields runs askField for every field defined in meta and returns
// the resulting key/value map. Fields whose ShowIf condition does not
// match are skipped. Internal fields are not written to the output.
// Empty optional answers are dropped.
func collectFields(asker Asker, meta *providers.Definition) (map[string]string, error) {
	answers := map[string]string{}
	output := map[string]string{}
	for _, field := range meta.CredFields {
		if field.HideFromInit {
			continue
		}
		if !showField(field, answers) {
			continue
		}
		value, err := askField(asker, field)
		if err != nil {
			return nil, err
		}
		answers[field.Key] = value
		if field.Internal {
			continue
		}
		if value == "" && !field.Required {
			continue
		}
		if value == field.Default && !field.Required {
			continue
		}
		output[field.Key] = value
	}
	return output, nil
}

// showField evaluates the ShowIf map against the already collected
// answers.
func showField(field providers.CredsField, answers map[string]string) bool {
	for key, want := range field.ShowIf {
		if answers[key] != want {
			return false
		}
	}
	return true
}

// displayName returns the human friendly FriendlyName registered for the
// given provider type, falling back to the type name itself when no
// metadata or FriendlyName is registered.
func displayName(typeName string) string {
	if meta, ok := providers.GetDefinition(typeName); ok && meta.FriendlyName != "" {
		return meta.FriendlyName
	}
	return typeName
}
