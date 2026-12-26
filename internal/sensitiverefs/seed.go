package sensitiverefs

// SeedConfig is the pattern config init seeds as .sensitive-refs.toml: a gitleaks config with its own rules only,
// so no secret rule of the gitleaks defaults fires as a sensitive reference. Its comments hold no value a rule
// matches, so the file never flags itself.
const SeedConfig = `title = "sensitive-refs"

# An IPv4 address. Allowed: the documentation ranges of RFC 5737 and loopback.
[[rules]]
id = "ipv4"
description = "IPv4 address"
regex = '''\b(?:(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])\.){3}(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])\b'''

[[rules.allowlists]]
description = "RFC 5737 documentation ranges and loopback"
regexes = [
  '''^(?:192\.0\.2|198\.51\.100|203\.0\.113)\.[0-9]{1,3}$''',
  '''^127\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$''',
]

# A machine name in a tailnet (MagicDNS).
[[rules]]
id = "tailnet-name"
description = "Tailscale tailnet name"
regex = '''(?i)\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.ts\.net\b'''

# A home directory with the name of its account, at the start or after a character that is no
# letter, digit, underscore, dot or hyphen: a
# directory named home inside a path is no hit.
[[rules]]
id = "home-path"
description = "Home directory path"
regex = '''(?:^|[^A-Za-z0-9_.-])/home/[A-Za-z0-9_][A-Za-z0-9._-]*'''
`
