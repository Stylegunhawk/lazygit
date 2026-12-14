package ui

import (
	"github.com/jesseduffield/lazygit/pkg/config"
	. "github.com/jesseduffield/lazygit/pkg/integration/components"
)

var ResizeStackedSidePanelsByDragging = NewIntegrationTest(NewIntegrationTestArgs{
	Description:  "Resize two stacked side panels by dragging the bottom edge of the upper one",
	ExtraCmdArgs: []string{},
	Skip:         false,
	Width:        120,
	Height:       30,
	SetupConfig:  func(config *config.AppConfig) {},
	SetupRepo: func(shell *Shell) {
		shell.EmptyCommit("initial commit")
	},
	Run: func(t *TestDriver, keys config.KeybindingConfig) {
		t.Views().Commits().
			Focus()

		t.Views().Files().
			HasHeight(8).
			// The bottom edge of the files panel is the boundary with the
			// branches panel below it
			Hover(5, 6)

		t.Views().Options().
			Content(Equals("Drag to resize | Double-click to reset"))

		t.Views().Files().
			ClickAndHold(5, 6).
			MouseMove(5, 9).
			MouseRelease()

		t.Views().Files().
			HasHeight(11)
		t.Views().Branches().
			HasHeight(5)

		// The drag doesn't focus either panel
		t.Views().Commits().
			IsFocused()

		t.Views().Commits().
			Hover(5, 2)

		t.Views().Options().
			Content(DoesNotContain("Drag to resize"))

		// The heights stay when another panel is focused
		t.Views().Branches().
			Focus()

		t.Views().Files().
			HasHeight(11)

		t.Views().Files().
			DoubleClick(5, 9)

		t.Views().Files().
			HasHeight(8)
		t.Views().Branches().
			HasHeight(8)
	},
})
