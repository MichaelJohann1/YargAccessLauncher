# Changelog

12/24/2026 (0.1.15):

- Fixed: the Discord link in the read me and the contributing guide had expired. Both now have a new link that works.

12/23/2026 (0.1.14):

- New: the Chart editor lists Rock Band songs, both packed CON files and extracted folders with a songs.dta. Opening one splits its audio into stems (drums, bass, guitar, keys, vocals and the rest of the song), and Edit as project saves them with a song.ini made from the song's details. Songs with encrypted audio open without audio, and the editor says so.
- Fixed: a chart made as a .chart file plays the same in YARG after the Chart editor saves it. Some notes played as hammer-ons in the original turned into strums, short sustains were cut, a cymbal on Expert could become a tom because of an easier difficulty, a drum chart without cymbals became a pro drums chart, and the song name, artist and other details written only in the .chart were lost. Lyrics in a .chart are now kept too, so YARG still shows them. The song.ini setting hopofreq and .chart files saved as UTF-16 are now read too, by the editor and the song preview.
- Fixed: when a guitar note is under both a forced hammer-on marker and a forced strum marker, the song preview now plays it as YARG does: the marker that ends last wins. A forcing marker with no length now counts for the note at its start.

12/18/2026 (0.1.13):

- The Chart editor help opens as a web page in its own window, like the Documents tab. Each topic has a heading and the steps, stem names, settings and keys are lists, so a screen reader moves through it by heading (H) and by list (L). The keys are grouped under a heading for each kind of key and each part. Escape closes it, and Open in browser shows it in your web browser. Without Edge WebView2 it shows as text, as before.

12/18/2026 (0.1.12):

- New: the Chart editor tab, for making charts by ear. Every note is spoken and played with the mod's own sounds. Read the Chart editor help (the button on the tab, Alt+H) before you start: it explains starting a song, naming the audio files, saving and getting the song into YARG, and lists every key.
  - Existing charts lists the charts you downloaded through Chorus or copied into your song folders. YARG's official setlists and other DLC can't be opened. Enter opens one read only, to move through it and listen. Edit as project (Control+Enter) copies it into a new project, where you can change it and use play mode.
  - Projects holds your own charts, each one .sng file in the Chart Projects folder next to the launcher. New project, open, rename, duplicate, delete and Add stems. Saving copies the project into the Chorus song folder for YARG and replaces that copy on every save, so the song is never there twice. If another chart with the same name is already in that folder, saving asks whether to replace it.
  - In the editor, Control+K or the count-in box in Song details (Alt+Enter) puts one or two bars of clicks before a song that starts right away. The chart, loop markers and selection move later, and every stem gets the same silence in front. Undo takes it back, and Control+K or a 0 in Song details removes it.
  - Audio editing never changes your audio files. The project keeps them as they were and stores the count-in and deleted stems beside them; only the copy saved for YARG has them put in.
  - Control+O imports a score into the open chart. When the song has audio it asks whether to keep that audio and bring in only the chart, to line it up, or to use the score's sounds. Control+Shift+Delete deletes a stem; undo brings it back, and its file stays in the project.
  - Chart guitar, bass, rhythm, five-lane keys, four-lane, pro and five-lane drums, pro keys, vocals and harmonies, with star power, solos, sections, hammer-ons, taps, open notes, cymbals, ghost and accent notes, fills, rolls, trills, lyrics and phrases.
  - Note input: N turns it on, the number row picks the duration, and letter keys enter notes. Positions and lengths are read in beats and percent, like beat 2 50%.
  - The song's audio is laid out as tracks: change each stem's volume, mute it or solo it while the song plays. Each stem's track is its part, and in play mode a miss mutes the part's stem until the next hit.
  - Import score on Projects: a MIDI or MusicXML score becomes a whole project. Piano becomes pro keys and keys, voices become vocals and harmonies with their lyrics, and tempo, time signatures and sections come along. Every difficulty is made for you, and the audio is made from the score with free instrument sounds, downloaded once (215 MB), or with built-in sounds that need no download (piano, a soft choir, six guitars, six basses and a drum kit). Guitar and bass parts play on guitar and bass sounds; when the score doesn't say which instrument a part is, its name decides. The first import asks which, with a Don't ask again box; Sounds for imported scores on the Settings tab changes it.
  - Calibrate timing in the editor settings (F3 in a chart, or Editor settings on the Chart editor tab): press Space on 24 clicks, and play mode takes off the delay it measures, so hits land.
  - Tap the tempo, change tempo and time signatures, and line the chart up with the audio by ear, with the metronome. M turns the metronome on and off while the song plays, without a skip.
  - Play mode (P) plays your chart the way the game does and you play along, with the mod's Play Styles: Play What You Hear or Listen and Repeat, Call Length, Cue Repeated Notes and the look-ahead. With Listen and Repeat, Space plays the song the same way. F3 has these settings and the editor's own (metronome, note sounds, speaking stage events). The editor keeps its own settings and doesn't read the ones in the game; it starts on Play What You Hear, Look-ahead 300 and Drums Look-ahead 200.
  - T and Shift T change the part and keep the difficulty you picked with Alt+D, so Easy guitar goes to Easy bass.
  - Control+Shift+R makes Hard, Medium and Easy from Expert as a first draft. Control+Shift+A fills in animations, camera cuts and lighting, or adds a stage event at the cursor.
  - F7 checks the chart for problems. Undo and redo work for every change.
  - Keyboards, Xbox style guitars, drum kits and gamepads, DualSense and DualShock 4 pads, and MIDI keyboards and drum kits all play in play mode. A MIDI keyboard plays pro keys at each key's own pitch, C3 to C5.
  - The tab has buttons for the Chorus Encore application guide and the Chorus Encore Discord, for sharing a finished chart. Read the guide before you submit a song; problems with submitting are for the Chorus Encore team, on their Discord.
- Fixed: installing or updating the mod now copies nvdaControllerClient64.dll into the game folder. The mod package has it, but the launcher skipped it when unpacking, so the mod couldn't tell when NVDA finished speaking. The launcher now says when it is missing, and Repair adds it.
- New on the Settings tab: an Open folder button next to each folder, to open it in File Explorer.
- The read me has a section on the chart editor.
- The Documents tab has the YargAccess 0.1.11 changelog: accessibility presets and Speak Stage Events.

12/13/2026 (0.1.11):

- The song preview sounds like YargAccess 0.1.10: every song in the same key, held notes as a soft hiss with no pitch, and no beat ticks.
- The Preview key list is removed.
- Preview look-ahead offers the game's Look-ahead setting or 150, 200, 250 or 300 milliseconds. The preview reads your Look-ahead in milliseconds again.
- The preview starts on Play What You Hear when the game has no Play Style saved.
- The Documents tab has the YargAccess 0.1.10 changelog.

12/12/2026 (0.1.10):

- The Documents tab has the YargAccess 0.1.9 changelog: improved logging for profiles.

12/12/2026 (0.1.9):

- The song preview uses your Look-ahead and Drums Look-ahead as note values at the song's tempo, as YargAccess 0.1.8 does.
- New on the Download songs through Chorus tab: Preview look-ahead, a sixteenth, eighth or quarter note, or the game's Look-ahead setting. It is remembered for each chart until you close the launcher.
- The Documents tab has the YargAccess 0.1.8 changelog: look-ahead as note values, cues that keep their volume when the music is turned down, disabled settings that say why, and F3 to open the YargAccess settings.

12/9/2026 (0.1.8):

- The song preview follows a song's key changes, as YargAccess 0.1.7 does. With Play What You Hear the new key starts with the first note after the change. With Listen and Repeat a pattern you hear before the change stays in the old key.
- New on the Download songs through Chorus tab: Preview key and Preview call length, like the game's Accessibility Modifiers but for the preview only. Preview key plays the note sounds in a key you pick, and Preview call length sets how many bars each Listen and Repeat pattern lasts. Both are remembered for each chart until you close the launcher.
- The preview picks the same key as the game for more songs: a sung note that slides to another pitch now counts as one note, as it does in YARG.
- The preview's Beat Ticks are the game's woodblock, higher and louder on the first beat of each bar. They were still the old soft ticks.
- The preview's spoken summary says how many bars each Listen and Repeat pattern has. It said notes before.
- The Documents tab has the YargAccess 0.1.7 changelog: Accessibility Modifiers on the difficulty screen, note sounds that follow a song's key changes, and menu music keys on the computer keyboard only.

12/3/2026 (0.1.7):

- The Documents tab has the YargAccess 0.1.6 changelog: Listen and Repeat with other players cuts only player one's part.

11/30/2026 (0.1.6):

- The song preview's Listen and Repeat plan matches YargAccess 0.1.5 again at time signature changes.
- The DLC notes and details boxes are big enough to read whole lines, instead of one word per line.
- The Documents tab has the YargAccess 0.1.5 changelog.

11/27/2026 (0.1.5):

- The Documents tab has the YargAccess 0.1.4 read me and changelog: tutorial practice lists the computer keyboard and asks which device to use when more than one fits.

11/27/2026 (0.1.4):

- The Documents tab has the YargAccess 0.1.3 changelog: calibrator fixes for controllers and Back, and the new Setting your timing page in Getting Started.

11/27/2026 (0.1.3):

- The song preview's Listen and Repeat matches YargAccess 0.1.2 at time signature changes: each listen bar is as long as the bar you answer.
- The song preview follows the Mono Sound setting.
- Fixed: after you closed a document on the Documents tab, Tab moved into an empty page (about:blank) that you could not leave.

11/20/2026 (0.1.2):

- The song preview's Listen and Repeat now matches YargAccess 0.1.1: patterns are whole bars that start on a bar line, and Call Length is 1, 2 or 4 bars, 2 by default.

11/18/2026 (0.1.1):

- The Download songs through Chorus tab lists the newest charts when it first opens, so you can browse without searching. Browse all charts clears the search boxes and lists every chart in the chosen order, and Go to page jumps to a page number.
- Search and browse results no longer list the same chart twice. Chorus Encore sends a chart once for every pack it is in.

11/17/2026 (0.1.0):

- Initial test release of the YARG Access launcher.
