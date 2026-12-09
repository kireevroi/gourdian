# Rules

[← README](../README.md)

The Rules page on the dashboard lists every rule with how often it fired in your last 10 matches.

**Built-in rules** can be switched off, limited to certain positions, given another severity, made silent or always spoken, and retuned: how long a problem must last before a warning, how often it repeats, the HP percentage, the gold threshold and so on. **Reset to default** undoes the changes. A few arrive switched off — advice rather than mistakes, such as the two about Aghanim's Shard and the two that suggest an item against the enemy line-up — and wait for you to turn them on.

**Your own rules** are cards:

- **When**: while the conditions hold (for some seconds), the moment they become true, when something happens (the horn, you die or respawn, level up, get a kill, get an item, Roshan dies, the Aegis is picked up), or at game times (first, every, until, and how early to warn).
- **If**: all or any of a list of conditions on about 50 game values: clock, gold, HP and mana, level, K/D/A, last hits against pace, items owned, in the stash or ready, charges, abilities and ultimate ready, buyback, being in base, your position, who is on each side, and more.
- **Then**: the text to show, what to say (or nothing), the severity, whether it counts as a mistake in your habits, and how often it may repeat. Text can include values like `{gold}`, `{clock}`, `{respawn}` or `{item_name:black_king_bar}`.

While a match runs, each condition shows its current value and whether it holds. **Run on recording** replays a recorded match through the rule and lists every time it would have fired.

Start from templates (Save for BKB, use Magic Wand when low, low mana, Lotus pool, night falls, shop while dead, ultimate is up, unspent talent, idle in base, enemy picked a hero), duplicate rules, and export or import them as JSON.

## Rules about the line-ups

With **Read the enemy picks off your screen** on (Settings › Pick help), the draft is kept for the match and rules can test it:

| Value | Meaning |
|---|---|
| The enemy line-up is known | the draft was read, so the values below mean something |
| The enemy has the hero / Your team has the hero | pick a hero; your own hero isn't counted as an ally |
| Enemy heroes that are / Allied heroes that are | how many carry a trait |
| `{enemy_names}`, `{enemy_named:invisible}` | their names, for the alert text |

The traits are OpenDota's role tags — disabler, nuker, durable, escape, initiator, pusher, carry, support — plus two kept by hand in the app, because no role says them: heroes that turn invisible and heroes that dodge attacks. Those two lists follow the heroes' abilities and are looked over with each patch.

Three built-in rules use them. A support with no Dust, Sentry Wards or Gem is reminded to carry detection when an enemy turns invisible. The other two arrive switched off: a Black King Bar for a core against three or more disablers, from 20:00, and a Monkey King Bar for a carry or mid against a hero that dodges attacks, from 25:00.

Without the screen reading, or in a match whose draft wasn't read, none of these is ever true and the rules stay silent. Nothing says where an enemy is or what they carry; the rules only know who was picked. **Run on recording** uses the enemy heroes saved with that match; allies aren't saved, so conditions about your own team don't hold there.

Rules are stored in `trainer.data` with everything else. Built-in defaults come with the app, so updates can improve them unless you changed that rule.
