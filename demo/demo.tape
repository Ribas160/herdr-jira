# Regenerate docs/demo.gif from the repository root: vhs demo/demo.tape
# The demo binary serves invented tickets from an in-memory fake Jira.

Output docs/demo.gif

Require go

Set Shell "bash"
Set Theme "Catppuccin Mocha"
Set FontSize 14
Set Width 1200
Set Height 720
Set Padding 12
Set Framerate 15
Set TypingSpeed 90ms

Hide
Type "go build -o /tmp/herdr-jira-demo ./demo && clear && /tmp/herdr-jira-demo"
Enter
Sleep 6s
Show

# list
Sleep 3s
Down
Sleep 600ms
Down
Sleep 600ms
Down
Sleep 1s

# search
Type "/"
Sleep 400ms
Type "cart"
Sleep 2.5s
Escape
Sleep 1s

# filters form: the status picker, then apply
Type "f"
Sleep 1.5s
Down 2
Sleep 600ms
Space
Sleep 1.2s
Down 5
Sleep 500ms
Space
Sleep 1.2s
Enter
Sleep 1.5s
Enter
Sleep 2s

# ticket
Up 8
Sleep 800ms
Enter
Sleep 3.5s
Type "2"
Sleep 3s
Type "3"
Sleep 2.5s

# status change
Type "t"
Sleep 1.5s
Down 2
Sleep 800ms
Enter
Sleep 2.5s

# back, sort by due date, help
Escape
Sleep 1.5s
Type "s"
Sleep 1.2s
Down 3
Sleep 700ms
Right
Sleep 900ms
Left
Sleep 700ms
Enter
Sleep 2.5s
Type "?"
Sleep 3s
Escape
Sleep 600ms
Type "q"
Sleep 500ms
