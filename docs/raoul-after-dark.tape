# From the checkout: go build -o build/raoul-vhs ./cmd/la-famille
# Then: vhs docs/raoul-after-dark.tape
Output build/raoul-after-dark.mp4

Set Shell "bash"
Set Width 1920
Set Height 1080
Set Padding 18
Set FontFamily "Menlo"
Set FontSize 22
Set Theme "TokyoNight"
Set Framerate 30
Set TypingSpeed 80ms

# Start on the marquee, not a shell prompt. Build only the disposable site.
Hide
Type@1ms `bin="$PWD/build/raoul-vhs"; cd "$(mktemp -d "$PWD/build/raoul-set.XXXXXX")" && "$bin" init && COLORTERM=truecolor "$bin" tui`
Enter
Sleep 1500ms
Show
Sleep 2600ms

# Bake the site, then take a lap through the menu.
Enter
Sleep 2700ms
Enter
Sleep 650ms
Down@280ms 8
Sleep 750ms
Enter

# Hat toss, kickflip, crescendo, bubble bath.
Sleep 1100ms
Space
Sleep 2250ms
Right
Sleep 1050ms
Space
Sleep 2250ms
Right
Sleep 1050ms
Space
Sleep 2250ms
Right
Sleep 1050ms
Space
Sleep 2250ms

# Curtain call.
Right
Sleep 1150ms
Escape
Sleep 1600ms
Hide
Type "q"
Sleep 350ms
