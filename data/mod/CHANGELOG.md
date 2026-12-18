# Changelog

12/18/2026 (0.1.11):

- New: Accessibility Preset, the first setting on the YargAccess tab, sets all the sound volumes in one step.
  - Default: every sound at full volume.
  - Follow the Music: the same, but the Hit sound is silent, so nothing plays for each note you hit and you follow the song.
  - One Ear: Default with Mono Sound on.
  - Karaoke: the vocal sounds at half volume and YARG's own vocals volume at 0, so you sing without the singer. Choosing any other preset brings the singer back to the level it had.
  - Custom: your own volumes. Changing any volume switches to Custom, and choosing Custom again brings your own volumes back.
  - Every preset except Custom also turns Cue Repeated Notes on.
- Cue Repeated Notes now starts on, so every note plays its sound. If you already have it set, you keep your choice.
- New setting: Speak Stage Events. When a chart has stage events, it says them as they happen: lighting changes, camera shots, effects such as fog, spotlights, the crowd singing along, and what each band member is doing, for example "Lighting: chorus" or "Guitarist: solo". It is off at first, because it talks over the note sounds, and it stays quiet when Speech During Songs is Off. It follows practice loops, slowed songs and jumps in a song.
- The Settings tutorial has two new pages, Accessibility Preset and Stage events, and its page on repeated notes now says Cue Repeated Notes starts on.

12/13/2026 (0.1.10):

- Every song now plays its note sounds in the same key, so the sounds are easy to follow from song to song. The mod no longer works out each song's key or changes key with it.
- Held notes and held pro keys now sound as a soft hiss with no pitch, so they never clash with the song. There is no pitched tone for held notes any more.
- Beat Ticks is removed, along with the beat and bar sounds.
- Look-ahead and Drums Look-ahead are in milliseconds again: 150, 200, 250 or 300. 300 is recommended for guitar, bass and keys, and 200 for drums. The note values are gone. Nothing goes above 300, so a note's sound never runs into the next one, and a longer saved value becomes 300.
- Play What You Hear is now the default Play Style. If you already picked one, you keep it.
- Accessibility Modifiers is removed from the difficulty screen, and with it the per-song Call Length and Tone Key. Call Length is the setting on the YargAccess tab, which F3 opens from any menu.
- F3 now opens the YargAccess settings as the mod's own list, read and shown like the F1 help, instead of opening the game's Settings menu. Up and Down move, Left and Right change a value, Enter turns a checkbox on or off or opens a volume page, Escape or Backspace go back, and F3 closes it, saying "Closed" and then the menu item you were on. Changes save at once. It also opens from the pause menu, and closing it there with Escape leaves the song paused.
- In the practice pause menu, Set A Position, Set B Position and Clear A/B now say the new position when you press them. Before, they changed it silently. The Practice Mode tutorial has a page about them.
- The tutorials are updated to match.

12/12/2026 (0.1.9):

- Improved logging for profiles. The log lists every profile when the game starts, each profile's binds when it connects, the controller type picked for a gamepad, binds added or removed in the binding editor, and how many times each button was pressed in a song. This helps find out why a controller isn't working.

12/12/2026 (0.1.8):

- Look-ahead and Drums Look-ahead are now note values: a sixteenth, eighth or quarter note at the song's tempo, so the time follows the song, longer when it is slow and shorter when it is fast. An eighth note is recommended. The millisecond choices are gone, and everyone starts on an eighth note.
- The accessibility cues keep their own volume when you turn YARG's master music volume down. Only the Accessibility Cues volumes change them.
- Settings that do nothing in the mode you play, or with your other settings, stay in the list and say "disabled" and why after their name, for example "Call Length, disabled, only for Listen and Repeat". They can't be changed until they apply.
- Accessibility Modifiers shows Call Length with Play What You Hear as disabled, instead of leaving it out.
- The tutorials name your look-ahead as a note value, and the Look-ahead page explains it.
- New: F3 opens the YargAccess settings from any menu. F1 help and the Getting Started tutorial list it.

12/9/2026 (0.1.7):

- New on the difficulty screen: Accessibility Modifiers, under Modifiers. Enter opens it. Call Length sets how many bars each Listen and Repeat pattern lasts in that song, and Tone Key sets the key its note sounds play in. Both are kept for the song.
- The note sounds follow a song's key changes. With Play What You Hear the new key starts with the first note after the change. With Listen and Repeat a pattern you hear before the change stays in the old key, and the new key starts at the change.
- A key you choose with Tone Key replaces the song's first key, and later keys move by the same step.
- The Difficulties tutorial has a new page, Accessibility Modifiers, and the Getting Started and Settings tutorials point to it.
- The menu music keys are on the computer keyboard only: F5 names the song, F6 pauses or plays it, F7 goes back and F8 skips. The controller's stick clicks and the guitar's Select with Red or Orange no longer control the music.

12/3/2026 (0.1.6):

- Listen and Repeat with other players cuts only player one's part. Friends and bots play the whole chart. Before, every player's part was cut.

11/30/2026 (0.1.5):

- Listen and Repeat at time signature changes works as it did in 0.1.1 again: the 0.1.2 change that matched each listen bar to the bar you answer is undone.
- New on the YargAccess tab: Announce Time Signatures says a change before it comes, for example "7 4 time next bar", or "in 2 bars" when one bar is too short to say it in time. It is on at first, and silent when Speech During Songs is Off.
- Beat Ticks is now a woodblock, higher and louder on the first beat of each bar, so it no longer sounds like the hit sounds.
- PlayStation controllers (PS3, PS4 and PS5) hear their own button names: Cross, Circle, Square, Triangle, L1, R1, L2, R2, Create or Share, and Options.
- Start on a controller pauses a song again when its profile also has the keyboard or another device.
- The Vocals tutorial calls the percussion cue a hard double knock, so it is not mixed up with the Beat Ticks woodblock. The Settings tutorial and Sound Glossary cover the new options.

11/27/2026 (0.1.4):

- Tutorial practice and Practice The Buttons list the computer keyboard as a device. When more than one device could be played on, such as the keyboard and a controller, they ask which one to use instead of picking the controller. The device you pressed last is first in the list.
- The read me and the Getting Started tutorial say how the device is chosen.

11/27/2026 (0.1.3):

- The calibrator works with a controller or guitar that has no profile. Every button counts as a tap except B, Red and View or Select, and the prompt now says which button to avoid.
- Back while the calibrator waits for your first press no longer starts the clicks for a moment, and stopping the clicks early turns YARG's Whammy FX setting back on.
- Strum, the d-pad and the arrow keys no longer read the help list while the clicks play. The calibration result is spoken in your language.
- The Getting Started tutorial has a new page, Setting your timing, before the song library, that walks you through the calibrator. The Settings tutorial now points to it.

11/27/2026 (0.1.2):

- Listen and Repeat handles time signature changes. Each listen bar is now as long as the bar you answer, so the calls stay on the beat in songs with time signature changes. Where the bar length changes, a pattern gets shorter or starts a bar later.
- New on the YargAccess tab: Mono Sound plays every cue from the centre, for players who hear with one ear or use one speaker. Pitch still tells the lanes apart. The Settings tutorial has a page on it.

11/20/2026 (0.1.1):

- Listen and Repeat patterns are now whole bars of music and always start on a bar line, instead of a number of notes. Call Length is 1, 2 or 4 bars. 2 bars is the new default and recommended, and a length you saved before this update goes back to 2 once.
- New on the YargAccess tab: Duck Music During Listen makes the song quieter while a Listen and Repeat pattern plays, and Ducking Amount sets how much quieter. It is off at first.
- The Getting Started tutorial was rewritten as one walk-through in a clearer order: the basics, getting songs, profiles and game modes, how a song works, the play styles, the song library, and playing with others or with bots.
- Drums: if YARG gives no lane positions, the pads now play from fixed places, left to right, instead of all from the centre.
- Replays and Listen and Repeat best scores from before this update keep their old note groups. History reads them as notes and new ones as bars.

11/17/2026 (0.1.0):

- Initial test release of YargAccess.
