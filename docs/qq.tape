# Run with make demo. VHS 2 records the terminal and cursor as separate layers.
Output frames/
Require bash
Require qq

Set Shell bash
Set Width 1920
Set Height 1080
Set Padding 32
Set Margin 16
Set MarginFill "#1c1c1c"
Set BorderRadius 10
Set WindowBar Colorful
Set FontFamily "JetBrains Mono"
Set FontSize 24
Set LineHeight 1.0
# Retrobox dark
Set Theme { "background": "#1c1c1c", "foreground": "#ebdbb2", "cursor": "#fbf1c7", "black": "#1c1c1c", "red": "#cc241d", "green": "#98971a", "yellow": "#d79921", "blue": "#458588", "magenta": "#b16286", "cyan": "#689d6a", "white": "#a89984", "brightBlack": "#928374", "brightRed": "#fb5944", "brightGreen": "#b8bb26", "brightYellow": "#fabd2f", "brightBlue": "#83a598", "brightMagenta": "#d3869b", "brightCyan": "#8ec07c", "brightWhite": "#ebdbb2" }
Set Framerate 12
Set TypingSpeed 35ms
Set CursorBlink false

Hide
# Use octal bytes for ❯ so the prompt also works in a C locale.
Type@15ms "PS1='\[\e[35m\]\342\235\257\[\e[0m\] '; clear"
Enter
Sleep 300ms
# Only screenshots include the window bar and margins in VHS 2.
Screenshot window.png
Show
Sleep 500ms
Type "qq -I deployments.yaml"
Sleep 400ms
Enter
Sleep 1.5s

# Complete a field from the YAML, then a jq function with inline help.
Tab
Sleep 700ms
Down
Sleep 900ms
Enter
Sleep 800ms
Type " | map(sel"
Tab
Sleep 2.8s
Enter
Type@30ms ".status.readyReplicas < .spec.replicas"
Right
Type ")"
Sleep 1.8s
Enter
Type@25ms "| map({name: .metadata.name, ready: .status.readyReplicas, target: .spec.replicas})"
Sleep 3s

# Change both the preview and the final output from JSON to CSV.
Ctrl+o
Sleep 900ms
Up@180ms 6
Sleep 1s
Enter
Sleep 2.5s
Escape
Sleep 2s

Type "clear"
Enter

Type "qq '.metadata' deployment.yaml -o toml"
Sleep 300ms
Enter
Sleep 2s
Type "qq '.module.vpc[0] | {name, cidr, azs}' main.tf -o yaml"
Sleep 300ms
Enter
Sleep 2.5s
Type "clear"
Enter

Type "qq 'map(select(.Temperature > 23) | {Location, Temperature})' sensors.csv -o csv"
Sleep 300ms
Enter
Sleep 2.5s
Type "cat user.msgpack | qq -i msgpack -o yaml"
Sleep 300ms
Enter
Sleep 2.5s
Type "clear"
Enter

Type "qq deployment.yaml -o gron | grep image | qq -i gron -o yaml"
Sleep 300ms
Enter
Sleep 4s
