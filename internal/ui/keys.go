package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
)

const boxHintGap = "   "

type keyMap struct {
	quit        key.Binding
	forceQuit   key.Binding
	refresh     key.Binding
	retry       key.Binding
	up          key.Binding
	down        key.Binding
	open        key.Binding
	search      key.Binding
	openFilters key.Binding
	sort        key.Binding
	status      key.Binding
	browser     key.Binding
	copyURL     key.Binding
	help        key.Binding
	closeHelp   key.Binding
	clearSearch key.Binding
	searchKeep  key.Binding
	searchClear key.Binding
	searchList  key.Binding

	back        key.Binding
	sections    key.Binding
	description key.Binding
	commentsTab key.Binding
	filesTab    key.Binding
	scroll      key.Binding
	openImage   key.Binding
	nextImage   key.Binding

	previousImage key.Binding
	followImage   key.Binding
	previewImage  key.Binding

	pickerUp     key.Binding
	pickerDown   key.Binding
	pickerToggle key.Binding
	pickerApply  key.Binding
	pickerReset  key.Binding
	pickerCancel key.Binding

	filterUp      key.Binding
	filterDown    key.Binding
	filterPick    key.Binding
	sortUp        key.Binding
	sortDown      key.Binding
	sortDirection key.Binding

	formField  key.Binding
	formOption key.Binding
	formChoose key.Binding
	formApply  key.Binding
}

func defaultKeys(previewKey string) keyMap {
	return keyMap{
		quit:        key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "close")),
		forceQuit:   key.NewBinding(key.WithKeys("ctrl+c")),
		refresh:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		retry:       key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "retry")),
		up:          key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑↓", "move")),
		down:        key.NewBinding(key.WithKeys("down", "j")),
		open:        key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open")),
		search:      key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		openFilters: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "filters")),
		sort:        key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort")),
		status:      key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "status")),
		browser:     key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "browser")),
		copyURL:     key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy url")),
		help:        key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		closeHelp:   key.NewBinding(key.WithKeys("esc", "?"), key.WithHelp("esc", "close")),
		clearSearch: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear search")),
		searchKeep:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "keep")),
		searchClear: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear")),
		searchList:  key.NewBinding(key.WithKeys("down"), key.WithHelp("↓", "list")),

		back:        key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		sections:    key.NewBinding(key.WithKeys("1", "2", "3"), key.WithHelp("1-3", "section")),
		description: key.NewBinding(key.WithKeys("1")),
		commentsTab: key.NewBinding(key.WithKeys("2")),
		filesTab:    key.NewBinding(key.WithKeys("3")),
		scroll:      key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑↓", "scroll")),
		openImage:   key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "image")),
		nextImage:   key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next image")),

		previousImage: key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←→", "image")),
		followImage:   key.NewBinding(key.WithKeys("right", "l")),
		previewImage:  key.NewBinding(key.WithKeys("p"), key.WithHelp("p", previewKey)),

		pickerUp:     key.NewBinding(key.WithKeys("up"), key.WithHelp("↑↓", "move")),
		pickerDown:   key.NewBinding(key.WithKeys("down")),
		pickerToggle: key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "toggle")),
		pickerApply:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "apply")),
		pickerReset:  key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "reset")),
		pickerCancel: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),

		filterUp:      key.NewBinding(key.WithKeys("up"), key.WithHelp("↑↓", "field")),
		filterDown:    key.NewBinding(key.WithKeys("down")),
		filterPick:    key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "pick")),
		sortUp:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑↓", "field")),
		sortDown:      key.NewBinding(key.WithKeys("down", "j")),
		sortDirection: key.NewBinding(key.WithKeys("left", "right", "h", "l"), key.WithHelp("←→", "direction")),

		formField:  key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "field")),
		formOption: key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑↓", "option")),
		formChoose: key.NewBinding(key.WithKeys("space", "enter"), key.WithHelp("space", "choose")),
		formApply:  key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "apply")),
	}
}

func (k keyMap) listHints() []key.Binding {
	return []key.Binding{k.up, k.open, k.search, k.openFilters, k.sort, k.status, k.browser, k.copyURL, k.refresh, k.help, k.quit}
}

func (k keyMap) searchHints() []key.Binding {
	return []key.Binding{k.searchKeep, k.searchClear, k.searchList}
}

func (k keyMap) pickerHints() []key.Binding {
	return []key.Binding{k.pickerUp, k.pickerToggle, k.pickerApply, k.pickerReset, k.pickerCancel}
}

func (k keyMap) filterFormHints() []key.Binding {
	return []key.Binding{k.filterUp, k.filterPick, k.pickerApply, k.pickerReset, k.pickerCancel}
}

func (k keyMap) filterSearchHints() []key.Binding {
	return []key.Binding{k.filterUp, k.pickerApply, k.pickerReset, k.pickerCancel}
}

func (k keyMap) sortHints() []key.Binding {
	return []key.Binding{k.sortUp, k.sortDirection, k.pickerApply, k.pickerCancel}
}

func (k keyMap) transitionHints() []key.Binding {
	return []key.Binding{k.pickerUp, k.pickerApply, k.pickerCancel}
}

func (k keyMap) formHints() []key.Binding {
	return []key.Binding{k.formField, k.formOption, k.formChoose, k.formApply, k.back}
}

func (k keyMap) detailHints() []key.Binding {
	return []key.Binding{k.sections, k.scroll, k.openImage, k.status, k.browser, k.copyURL, k.refresh}
}

func (k keyMap) viewerHints() []key.Binding {
	return []key.Binding{k.previousImage, k.previewImage, k.browser}
}

func (k keyMap) setupHints() []key.Binding {
	return []key.Binding{k.retry, k.quit}
}

func (k keyMap) previewHint() string {
	return joinHints(dotSeparator, k.open, k.status, k.browser, k.copyURL)
}

func (k keyMap) filterHints() string {
	return joinHints(summaryGap, k.openFilters, k.sort)
}

func (k keyMap) emptyActions() string {
	return keyHint(k.openFilters, "change filters") + dotSeparator + hintText(k.search)
}

func (k keyMap) pickerBoxHints() string {
	return joinHints(boxHintGap, k.pickerApply, k.pickerCancel, k.pickerReset)
}

func (k keyMap) sortBoxHints() string {
	return joinHints(boxHintGap, k.sortUp, k.sortDirection, k.pickerApply, k.pickerCancel)
}

func (k keyMap) transitionBoxHints() string {
	return joinHints(boxHintGap, k.pickerUp, k.pickerApply, k.pickerCancel)
}

func (k keyMap) formBoxActions() string {
	return joinHints(boxHintGap, k.formApply, k.back)
}

func (k keyMap) formBoxExtra() string {
	return boxHintGap + joinHints(dotSeparator, k.formField, k.formOption, k.formChoose)
}

func hintText(binding key.Binding) string {
	help := binding.Help()

	return help.Key + " " + help.Desc
}

func keyHint(binding key.Binding, desc string) string {
	return binding.Help().Key + " " + desc
}

func joinHints(separator string, bindings ...key.Binding) string {
	parts := make([]string, 0, len(bindings))

	for _, binding := range bindings {
		parts = append(parts, hintText(binding))
	}

	return strings.Join(parts, separator)
}

func renderHints(s styles, bindings []key.Binding) string {
	parts := make([]string, 0, len(bindings))

	for _, binding := range bindings {
		if !binding.Enabled() || binding.Help().Key == "" {
			continue
		}

		parts = append(parts, hintText(binding))
	}

	return s.dim.Render(strings.Join(parts, dotSeparator))
}

func renderBackHints(s styles, back key.Binding, bindings []key.Binding) string {
	return s.blue.Render(hintText(back)) + s.dim.Render(dotSeparator) + renderHints(s, bindings)
}
