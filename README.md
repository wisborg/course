# course

Say where a recorded course went — a run, a ride, a flight, or a route somebody planned —
from FIT, GPX, TCX, KML or KMZ, using map data already on your own disk. Nothing about the
course is sent to anybody.

```
make build
./course summary run.fit
./course summary --detailed run.fit
./course summary --depth locality --format json ride.gpx
```

`summary` prints one line — a chain of the places the course passed through,
`Richmond → Kew → Putney → Fulham` — and `--detailed` the change log behind it: a row each
time the course entered a different place, with how far in it was, and under it the date and
time the activity started, `started 2026-04-02 07:05:09 (UTC+10)`. That is by the clocks where
it was, as the watch had them; a file that does not say -- most GPX and TCX, and a few FIT -- has
it in UTC, `started 2026-04-01 21:05:09 UTC`, unless `--strava` finds the activity there. JSON
and YAML have it in UTC as `started_at`, and by the clocks there as `started_at_local` where the
file says.

`--depth` is the finest level named: `country`, `region`, `city`, `locality`, `macrohood`,
`neighbourhood`, `area` (a park, a campus, an airport) or `street`. Named water — a sea, a
strait, a bay — is named at every depth. The default, `auto`, takes the finest depth whose
change log has no more than `--max-rows` rows (25): a local run is named street by street,
a flight no finer than the towns it flew over -- a short hop fits street depth's rows easily,
but passes over its streets rather than along them -- and a long flight falls back to
countries and seas by itself. Auto only considers depths that
name something along the course and that the store holds the map for, and says on stderr
when it lacks some.

A summary finer than a locality names the place the whole course was in first —
`Sydney: Woolloomooloo → Darlinghurst` — chosen by `--prefix`: `city` (the city's mapped
extent where the store has city outlines, and otherwise the place whose reach the course
is most within — a big city reaches further than a town), `locality` (the locality level's own answer, which is the council where
suburb outlines answer it) or `none`. A loop run more than once is written once,
`4x (James Park → Hornsby)`, and a flight names the airports it left and reached where the
store holds them.

At street depth, a stretch on no named way -- a path along a creek, a station concourse -- is
named by its suburb when it is at least `--suburb-gap` metres long (300) or in a different
suburb from the streets either side, and otherwise left out of the line as a gap between
two streets. `--detailed` shows every stretch, with its length.

A course reports what its file recorded and nothing else. A GPX has no distance, so its
rows have none; a planned route has no times, so its rows have no elapsed time. Neither
is estimated.

## Flights

A course with a flight in it -- a stretch faster than anything taxis, for long enough -- gets
a block for each flight after the summary:

```
QF483 (QFA483) · Boeing 737-838 (B738) · VH-VXL
  from      SYD Sydney (Kingsford Smith) Airport, runway 34R
  to        MEL Melbourne Airport, runway 27
  times     out 07:42:08, off 08:02:10, on 09:13:51, in 09:22:52 UTC (still moving at the last report)
            block at least 1:40:44, air 1:11:41
  cruise    FL340 (highest FL380)
  speed     top 451 kn over the ground
  distance  419.01 nm flown, 381.11 nm direct
```

The flight number, aircraft and airport codes are what a Flightradar24 KML says about itself;
everything else is read from the track, so a phone's GPX taken on board gets a block too, with
what it can tell. The times are pilots' out, off, on and in: the first report away from the
stand, in the air, back on the ground and at the stand again -- each up to one report late.
Off and on need elevations, and without them there are none. A recording that ended before
the aircraft stopped says so, and its block time is then only a lower bound. Where reports
went missing just before off or on -- a tracker often loses an aircraft over the threshold
and finds it again on the taxiway -- the block says for how long, as that time is late by as
much; and the same before out or in, when the aircraft was already well under way by the end. A flight out of
the tracker's reach for an hour over the ocean is still one flight; only slow reports end one.

The runways are the ones the aircraft rolled along, from the OpenStreetMap runways in the store
round each airport -- the same map a summary fetches to name the airports -- and the end named
is the one it ran toward. A landing is also known by its final approach, lined up with the
runway's centre line, so a runway is named even when the roll went unreported; and a take-off
the tracker only saw once it was in the air by its first half-minute's climb-out, lined up the
same way. An airport the store has no map of has no runway.

An airport is the aerodrome the aircraft stood in, or, where the track starts already in the
air or ends still rolling, the one holding the runway it used; the summary's line then names it
at that end too. JSON and YAML say which, as `from_by` and `to_by`: `out` or `in` for the fix
of that event, `runway` for the runway -- whose middle, not the fix, the airport's `source`
and `distance_m` are then about.

Cruise is every level held for five minutes or more at three quarters or more of the highest
altitude the flight reached, so a step climb is several levels and a level-off on the way up is
none. A flight tracker's levels are whole thousands of feet -- an altitude within a hundred feet
of one is at it, and FL355 is not a cruise level -- while a GPS's heights may be any. A level
below the one before at the end of the flight, held for less than a quarter of an hour, is a
level-off in the final descent rather than a step down in cruise, and is not cruise either. A flight tracker's altitudes are
pressure altitudes, so above 18,000 ft -- above every transition altitude -- they are written as
flight levels; a GPS's are heights, and written as such. The top speed is over the ground, and
one held across three reports, so a tracker's single report of 800 knots is not it.

A hold -- the track going all the way round one way within twenty minutes -- gets a line of
its own, said from the airport the flight landed at:

```
  holding   1 lap left, 06:37:15–06:45:24 UTC (8 min), FL230 to FL210, 75 nm N of SYD
```

It begins where its first turn begins, and each lap ends where the track passes back by where
the lap began -- so a lap the controller cut short, sending the aircraft off past its start, is
a short lap, and the vectors after it are not the hold:

```
  holding   2 laps right (6 and 3 min), 09:27:31–09:36:27 UTC (9 min), 13300 ft to 8600 ft, 22 nm ESE of LHR
```

A loop that never comes back near its start is a lap once it has turned all the way round.
A turn onto final, half way round, is no hold, and nor are the S-turns of the vectors onto it;
two U-turns the same way in quick succession are a lap, and are written as one.

A go-around -- an approach that came down to within 2000 ft of the height the flight landed
from and climbed away again by 1000 ft or more -- gets a line too: when, the lowest it came,
the runway it was lined up with, and how long it was until the flight landed. One given up
far from where the flight landed, before a diversion, says where it was.

```
  holding   1 lap left, 18:26:35–18:35:38 UTC (9 min), 16200 ft to 11300 ft, 49 nm NE of DXB
  go-around 18:53:23 UTC from 650 ft on 30L, landed 15 min later
```

A go-around ends whatever was flown before it, so the approach and what follows are never
one hold. After one, a lap must come back by where it began: the circuit back to the runway
goes all the way round without being a hold, and nor are the turn off the missed approach
and the leg out to a hold -- the hold begins with its own first turn:

```
  holding   2 laps left (6 and 5 min), 00:57:44–01:07:59 UTC (10 min), at 15000 ft, 28 nm SSW of ZQN
  go-around 00:45:43 UTC from 1950 ft on 05, landed 40 min later
```

A landing given up after the wheels were on the runway -- the lowest point no higher than the
test that finds when the flight landed counts as the ground -- is said to have touched down,
rather than given a height that is only the tracker's reading on the runway:

```
  go-around 21:02:36 UTC after touching down on 24R, landed 13 min later
```

Go-arounds need elevations, as off and on do.

A flight is written in nautical miles, feet and knots, as fitdash writes one, unless `--units`
or `--unit` say otherwise. `--format json` and `yaml` give each flight under `flights`, in metres
and seconds, with each time's position.

### Trimming a file

```
./course trim --start 2024-10-12T07:18:33Z LX2804.kml    # -> LX2804-2024-10-12T07.18.33Z-finish.kml
./course trim --end -5m --out walk.gpx walk-and-drive.gpx
```

A flight tracker sometimes adds to a flight what the aircraft's transponder sent hours before
-- a night of it being towed round a hangar -- and the flight then reads as having left the
stand then, its block time nine hours long; merged with the flight before it, the two overlap.
`trim` writes a copy of the file with only the records from `--start` to `--end` in it, and
every other byte as it was. They take what `map`'s do (see [The map](#the-map)), resolved on the
course to the first report at or past `--start` and the last at or before `--end`, and every
record of the file between those two moments is kept. The copy goes to `--out`, or is named for
the stretch kept, in the current directory, and never over the file trimmed.

A Flightradar24 KML is trimmed -- its reports, and the trail drawn between each two of them --
and a GPX, its track points. A FIT file is binary, and a TCX's laps carry totals its records
would no longer add up to, so neither is; `map --start` and `--end` draw a stretch of any of
them.

## Strava

course reads your own activities on Strava as it reads a file, through your own Strava API
application. Register one at <https://www.strava.com/settings/api> with `localhost` as its
Authorization Callback Domain, put its client id and secret in `~/.config/strava.yaml`:

```yaml
strava:
  client_id: 12345
  client_secret: 0123abcd...
```

(or in `$STRAVA_CLIENT_ID` and `$STRAVA_CLIENT_SECRET`; `--strava-config` names another file; or in
the system's keychain, below), and log in once:

```
./course strava login                 # allow access in the browser; the token goes in the keychain
./course strava list --week           # this week's activities, with their ids
./course summary strava:1234567890    # an activity on Strava, as a course
./course summary --strava run.fit     # the watch's file, with Strava's title, description and segments
./course strava logout                # revoke access, and forget the login and what was fetched
```

The client id and secret can be kept in the system's keychain -- the macOS Keychain, the
Windows Credential Manager, or a Secret Service such as GNOME Keyring on Linux -- rather than in
the file, and the login is kept there where there is one, and in `strava-token.json` beside
`strava.yaml` where not; a login in that file from before is moved into the keychain at its
first use. `SECRETS_STORE=file` keeps the keychain out of it.

```
./course secrets status                       # what is set, and where -- never what it is
./course secrets set strava/client_secret     # typed unseen, or piped in from a password manager
```

`strava:ID`, or the activity's page `https://www.strava.com/activities/ID`, is a course wherever a
file is. What Strava keeps of the recording is less than the watch's file -- no developer fields,
running dynamics or timer events -- so where you have the file, `--strava` on `summary` or `map`
gives it what only Strava has instead: the title of the activity that started when the file did,
what was written about it, and the segments it went through. The summary puts the title above
its line; `--detailed` adds the activity's page; what it was marked as -- race, long run or
workout, commute, on a trainer, entered by hand; how hard it was -- its Relative Effort and your
perceived exertion; Strava's reckoning of the energy spent and, with power, the work done; the gear it was done in or on, by name and the distance logged with it; the
description; and the segments, each with when it was entered and how long it took. JSON and YAML
carry all of it, Relative Effort as `relative_effort` (Strava's API calls it `suffer_score`).
`--strava-gear` also asks for the gear's brand, model and description, a request more.

An activity with no positions -- a ride on a trainer, a treadmill run -- has no places to name,
and a summary of one alone fails as ever; with `--strava`, or as `strava:ID`, it is summarised by
what Strava says about it instead: its title, and with `--detailed` the rest. A map's legend
takes the title unless `--title` gives one.

Nothing contacts Strava unless a command is given a `strava:` course or `--strava`, so a file
alone never needs an application set up. What is fetched is kept for a day, so an activity
edited on Strava since -- gear added, a title changed -- reads as it was until `--strava-refresh`
asks for it again; the new answer then replaces the old. What is kept is deleted after the day,
as Strava's [API Policy](https://www.strava.com/legal/api_policy) asks, and for the same reason
`reference add` refuses an activity on Strava: keep the file your device recorded instead. The
Policy also forbids using Strava data in operating an AI application, putting it into one's
context included.

## Weather

`summary --weather` says the weather the course was done in, as fitdash does: the range of
temperatures, the dew point and the wind, from [Open-Meteo](https://open-meteo.com/)'s model at a
place every 10 km along it (twenty spread evenly along one over 190 km). With `--detailed`, and in
JSON and YAML, a run also gets what the wind, the heat and the altitude cost it, each with what it rests on:

```
./course summary --weather --detailed run.fit
```

```
weather   15–16°C, dew point 10°C, wind 8 km/h from SSW, gusts 26 (Weather data by Open-Meteo.com)
  the wind cost about 4 s over the run: up to +5 s/km into it and -4 s/km with it behind; …
  the heat cost nothing: WBGT 13–14 °C in the shade, within the 7.5–15 °C races go best in
```

The wind's cost is Pugh's measure of what pushing through the air takes, at `--wind-exposure` --
`open`, `suburban` (the default) or `urban` -- of the 10 m wind reaching the runner; the heat's,
by the wet-bulb globe temperature in the shade, Mantzios and others' race data; the altitude's,
above 300 m, the oxygen uptake lost there. Both of the last are for a runner not acclimatised, and
`--acclimatised heat`, `altitude` or both leaves that cost out, since nothing published says by how
much acclimatisation reduces them. **Fetching sends the course's area and hours to Open-Meteo**,
once: the answer is kept under your user cache directory, and stderr says when a run sent
anything, with the credit the data's licence asks for wherever you publish what it says.

With `--detailed` a table follows: the weather where the course was when it got there, every
kilometre (or mile) on foot and every 5 on anything else, or at `--weather-every`'s spacing -- a
distance, `2km` or `1mi`, or a duration, `30m` (minutes, so metres are given as `0.5km`) or `1h`:

```
  elapsed     km  °C  dew  humidity  wind km/h  from  gusts  head  cross  sun W/m²
  0:00:00   0.00  10    6       76%         13   WSW     24    +8   10 L       410  overcast
  0:28:12   5.00  11    6       71%         14   WSW     25    -3   13 R       455  light rain
```

`head` is the 10 m wind against you, negative behind, and `cross` the wind across, from your left or
right. JSON and YAML carry the same rows, in SI units, as `weather.along`, with
`along_every_m` or `along_every_s`; `--weather-raw` adds `weather.places`, each place's hourly
readings as fetched.

The weather line opens with the most significant weather met over at least a tenth of the course
-- an hour's rain in a marathon, not a minute's -- from Open-Meteo's WMO weather codes, and JSON
and YAML give it as `weather_code` and `sky`, with `precipitation_mm` and `cloud_cover_pct`; each
row along the course has its own.

## Pauses

`summary --pauses` lists where the recording was paused, from the timer events a FIT file carries
-- the watch stopped by hand or by auto-pause:

```
./course summary --pauses run.fit
```

```
pauses: 2, 0:06:30 in all
     elapsed   active    km  paused UTC  resumed UTC      for  moved
  1  0:20:00  0:20:00  3.60    06:20:00     06:22:00  0:02:00   60 m
  2  0:41:15  0:39:15  7.05    06:41:15     06:45:45  0:04:30    3 m
```

`elapsed` is when the timer stopped, counted from the start with earlier pauses included;
`active` is the timer's own clock then, as the watch showed it; and `km` is how far along. `moved`
is how far apart the fixes either side of the pause are, in a straight line -- a walk on with the
watch stopped, or a ferry. Several files merged are paused between them, as in fitdash. The times
of day are in UTC, since the file does not say where it was.

The table follows the line, or the `--detailed` log; JSON and YAML carry it as `pauses`, with
`timer_events`, `total_s` and each interval's `paused_at`, `resumed_at`, `duration_s`,
`elapsed_s`, `resumed_elapsed_s`, `active_s`, `distance_m`, `resumed_distance_m`, the positions
either side, and `moved_m`. A GPX or TCX, and an activity read from Strava, carry no timer events,
so no pause can be located in one, and `summary` says so rather than that there were none.

## Where the places come from

An [osmbase](https://github.com/wisborg/osmbase) store: `osmbase boundaries` for country,
region and sea outlines, and `osmbase fetch` for the map the finer levels are read from.
A name read from OpenStreetMap data owes its credit, which `summary` prints with every
answer and writes into its JSON; see [NOTICE](NOTICE).

Without suburb outlines a suburb is the nearest suburb label, and where the town is a
nearest label too, a summary drops a suburb label more than 50 m farther off than the town's
(see `docs/plan.md`). Where OpenStreetMap maps suburbs as administrative boundaries,
`osmbase boundaries --osm EXTRACT` builds their outlines from an extract, and a suburb is
then the one the course was in. Australia's are mapped that way:

```
osmbase boundaries --osm https://download.geofabrik.de/australia-oceania/australia-latest.osm.pbf
```

The country and the states in the extract are never named as a town or a suburb; they are
Natural Earth's levels. New Zealand's and Denmark's extracts hold regions and districts but
no suburbs, and their outlines name a district, such as Horsens Kommune or Queenstown-Lakes
District, where a summary would otherwise name the town; `osmbase boundaries --osm` warns of
that when it builds one.

## The map

```
./course map run.fit                 # -> run.png
./course map --palette dark --width 1920 --height 1080 flight.kml
```

`map` draws the course over the map: the route, its start and finish, and a marker every
so many kilometres -- or miles, see [Units](#units) -- where the file recorded distance. The
start is a green pin with a "play" triangle and the finish a red pin with a checkered head
(one pin, half of each, where a course ends where it started), and each distance marker is
its number in a disc on the line; `markers.ends` and `markers.style` in the
[style](#map-styles) choose other looks, the dots of earlier versions among them. A stretch the recording has no fixes
for -- a tunnel, a flight over an ocean -- is dashed, because the straight line across it is
not where the course went. The picture carries the map data's credit in its corner.

A course across the antimeridian -- a flight from Sydney to San Francisco, a year of flights
round the Pacific -- is drawn with the Pacific in the middle, as the narrowest stretch of the
world that holds it, rather than the whole world the other way round with the crossings off
both edges. The map under it is drawn from the two sides of the meridian and joined, with the
names of places that reach over the meridian -- Fiji, Auckland -- written across the join; the
offers to fetch what the store lacks cover both. In 3d, and with `--compare`, the course is
drawn at its own longitudes as before.

```
./course map --terrain hike.fit      # the hills shaded, with contour lines
```

`--terrain` (or `map.terrain: true` in a style) shades the shape of the ground under the map
and draws contour lines, every fifth one labelled with its height; `--contours=false` keeps
the shading and leaves the lines out. The elevation comes from
[Mapterhorn](https://mapterhorn.com) and is kept beside the map's store, where `osmbase`
finds it too; what the view lacks is offered before it is fetched, like the map. The
picture's credit then names the elevation briefly, and the report prints its full notice --
for Copernicus GLO-30, a sentence its licence dictates -- which **whoever publishes the
picture must give with it**, in a caption or a description. See [NOTICE](NOTICE).

```
./course map --3d --palette outdoors hike.fit                 # the course over the hills, in perspective
./course map --3d --heading 200 --set view.pitch=50 hike.fit  # looking south-south-west, more steeply
```

`--3d` (or `view.mode: 3d`) draws the map in perspective instead, from a camera in the sky,
the ground shaped by its heights: the course, its colouring and its references lie on the
ground and follow it over hills, and the start, finish, distance markers and the names of
places stand upright where they are seen -- left out where a hill hides them. It needs the
terrain, and offers it as `--terrain` does; without it the ground is drawn level, and the
report says so. The camera takes in the whole course. `--heading` says which way it looks,
0 north; `auto`, the default, takes whichever bearing shows the course largest, which lays a
long course corner to corner. `view.pitch` (35° below the horizontal), `view.fov` (40°) and
`view.exaggeration` (1, true to life) are the rest of the camera. The `outdoors` palette's
greener woods and darker lines suit it best.

A flight -- a course with one in it, as the [flight block](#flights) finds it, with altitudes --
is drawn in the air instead: the course and its colouring at the altitude recorded, from stand
to stand, with its shadow thin and grey on the ground under it, so that a line high over a
place is not taken for one on the ground beyond it; `--shadow=false` (or `view.shadow: false`)
draws the flight alone. A stretch behind a hill is drawn faintly,
and the camera keeps room above the course for its height. The altitude is never drawn below
the ground: a flight tracker reports an aircraft on the ground at 0 wherever the airport is,
and a barometer reads a little low on the way down. Hills drawn higher by `view.exaggeration`
lift the flight with them. Anything else stays on the ground, a hike's GPS altitude being too
far off either way to draw it at: the line would float over the path in places and sink under
it in others. The report says how high the flight is drawn.

```
./course map --start 12km --end 15km marathon.fit         # -> marathon-12km-15km.png
./course map --start 1h05m --end 1:20:00 marathon.fit
./course map --start -5km marathon.fit                    # the last 5 km -> marathon-last5km-finish.png
./course map --start 2026-04-20T10:41:00-04:00 --colour pace marathon.fit
```

`--start` and `--end` draw a section of the course in detail -- the loops through a park, the
streets round a finish -- rather than all of it. The view fits the section, and the rest of
the course is drawn thin and grey where it passes through, so the way in and out, and a
stretch run again later, is seen without being taken for the section. Each is a distance along
the course (`12km`, `7.5mi`, `3nm`), a time into it (`45m`, `1h23m45s`, `1:30`, `1:23:45`, the
rightmost part always seconds) or a moment with its zone (`2026-04-20T10:41:00-04:00`, `...Z`),
as videofx's `--start` and `--end` take them -- only metres are not, as `m` is minutes there --
and the two need not be given the same way. A distance or a time with a minus counts back from
the finish: `--start -5km` is the last five kilometres, whatever the course's length, and
`--start -15m --end -2m` the quarter of an hour before the last two minutes. A moment takes no
minus, being on the clock already. A bare number is refused, being as likely kilometres as
seconds. Either may be left out, for the course's own start or finish; an end
past the finish is the finish, and a start back past the start is the start. The section is from the first point at or past `--start` to the
last at or before `--end`, and the report says where that is.

A section's distance markers are counted from the course's start, and as far apart as suit the
section's length, so two kilometres of a marathon have one at each kilometre; its pins are only
the start and finish it reaches. A colouring is the section's alone, its scale fitted to it,
and `--compare` colours the section from a comparison of the whole run. The band above the map
is still the whole activity's. Unless `--out` names it, the picture is named for the section,
so it does not overwrite the map of all of it.

The course is drawn thin and translucent, without a halo, so the streets, paths and names
under it show through. Where a reference is drawn whole beside it (see below), the lines are
drawn opaque instead, with a slim halo: two translucent lines over one another mix into a
third colour, and which is which is lost.

Names are written in the built-in Go font, and letters it lacks -- Thai, Indian scripts,
Chinese, Arabic -- in the first of the fonts given with `--font`, then of the common system
fonts this machine has (Arial Unicode and Apple's script fonts on macOS, Noto on Linux),
that has them. Arabic and Hebrew are drawn right to left, with Arabic's letters joined.
Scripts that reorder letters within a syllable, such as Devanagari and Myanmar, need a text
shaper for their exact forms and are drawn letter by letter. `--lang en` writes names in
English wherever the map has them, and `map` says when some letters had no font at all.
The system fonts are read on this machine and never copied anywhere.

### Map styles

How a map looks -- its palette and size, the size of its text and of the map's own names,
its legend and distance markers, the units it is labelled in, what its course is coloured by, and the colour, width,
opacity, style and halo of its lines -- is a style, made in three layers, each changing only what it says: the built-in defaults, then a
style file given with `--style`, then single settings given with `--set`. The file is YAML,
and so may be JSON.

```
./course map style > mytheme.yaml                 # every setting, with what it takes
./course map run.fit --style mytheme.yaml
./course map run.fit --style mytheme.yaml --set course.colour=#d32f2f --set reference.style=dotted
```

`course map style` prints the style the same flags would draw in, every setting with a
comment, so it starts a theme from the defaults and, given `--style` with an old theme,
brings it up to the settings there are now.

```yaml
palette: dark            # light, dark or outdoors; --palette is the same as --set palette=...
width: 1920              # the picture, in pixels; --width and --height are the same
height: 1080             #   as --set width=... and --set height=...
text:
  size: 13               # start, finish, distance numbers, legend, credit; scaled
map:
  label-size: auto       # the map's own names: auto is 13 pixels at any size, or a
                         #   size on a map 1000 across, scaled with the picture
view:
  mode: flat             # flat, or 3d; --3d is the same
  heading: auto          # with 3d, degrees from north, or auto; --heading is the same
  pitch: 35              # with 3d, degrees below the horizontal, 10 to 90
  shadow: true           # with 3d, a flight's track on the ground under it; --shadow is the same
header:                  # the band above the map; --stats and --weather are the same
  stats: [auto, power]   # numbers from the activity, [] for none
  weather: false         # true sends each activity's area and hours to Open-Meteo
legend:
  position: auto         # a corner, auto, or none; --legend is the same
  flight-title: "{number}: {from} → {to}"   # what a flight is called; none for its file's name
markers:
  every: auto            # distance units between distance markers, auto, or none
  style: disc            # the number in a disc, pin (a small pin), ring (a ringed disc), or dot
  ends: pin              # start and finish as pins, dot (dots labelled Start and Finish), or place (see Several activities)
units:                   # --units and --unit are the same; see Units
  system: metric         # metric or imperial
  distance: auto         # km, mi or nm, or auto for the system's
  elevation: auto        # m or ft
  speed: auto            # km/h, mph, kn or m/s
  pace: auto             # min/km or min/mi
  temperature: auto      # C or F
colouring:               # --colour, --grade-cap and --power-source are the same
  by: grade              # none, or pace, speed, grade-adjusted-pace, elevation, ...
  grade-cap: 15
  power-source: auto
  temperature-source: auto
  width: 3               # the coloured line's width
course:                  # the course, and with --separate every activity
  colour: "#ff5252"      # #rrggbb or #rrggbbaa, or auto for the palette's own
  colours: []            # with --separate, the 2nd, 3rd, ... activities' colours
  width: 4               # pixels on a map 1000 across, scaled with the map
  opacity: auto          # 0 to 1, or auto: 0.7, but 1 when a reference is drawn whole
  style: solid           # solid, dashed or dotted
  halo: auto             # pixels either side, or auto: slim when opaque, else none
activities:              # with --separate: settings for activity 1, 2, ... in turn
  - {}
  - colour: "#40c4ff"
reference:               # every reference
  colour: auto           # one colour for all, or auto to take colours in turn
  colours: []
  width: 2.25
  opacity: auto
  style: dotted
  beside: true           # where it shares a road with the course, beside it, not under
references:              # one reference, by its name
  Rhodes parkrun:
    colour: "#0077aa"
airports:                # what a flight's title calls an airport, by its code
  SYD: Sydney
  BLR: Bengaluru
```

A theme that colours its maps colours every map drawn with it; `--colour none` undoes that for
one map. `--compare` colours the course too, so with a style's colouring it is refused until
`--set colouring.by=none` is given as well.

A setting for one activity or one reference says only what differs from `course` or
`reference`. On the command line a setting's path is its keys joined by dots, an activity
numbered from 1 as on the map: `--set activities.2.width=5`,
`--set 'references.Rhodes parkrun.colour=#0077aa'`, `--set 'reference.colours=[#c2185b, #00695c]'`.
A colour may be typed without quotes. A setting the style does not have is refused by name,
in a file as on the command line, so a misspelt one is never silently ignored.

### Several activities

```
./course map warm-up.fit parkrun.fit cool-down.fit                # merged into one
./course map --separate warm-up.fit parkrun.fit cool-down.fit     # each on its own
```

Several files are merged into one activity, ordered by when each started -- a run recorded in
pieces, as fitdash merges them -- and drawn as one course, with a dashed gap wherever the
recording has one. `--separate` draws each as its own activity instead: in its own colour,
with its own distance markers and its own start and finish, numbered in the order the files
were given, and a legend line for each, its file's name or one `--title` for each file in
turn. Where one activity finishes and the next starts, the two are one pin, half green and
half red, labelled with both, "Finish 1 · Start 2". With `--colour`, the activities share one
scale, so the same colour is the same pace, or grade, on each.

A flight's ends are its airports, named by their codes as the flight tracker's file gives them,
and an airport is one place however many flights used it: a year of flights from home is one
pin at home labelled SYD, not a dozen starts and finishes -- the legend says which flights they
were. Places too close to draw apart on the map are one marker labelled with each, "ZQN · SZS ·
IVC", and every label goes beside its marker where it is clear of the others, of the markers
and of the legend: to the right, the left, a corner, above or below.

For a network of flights, `markers.ends: place` (or `--set markers.ends=place`) draws each place
as a small white ring instead of a pin: a pin for every airport on a map of the world is larger
than the country it stands in, and most places in a network are both a start and a finish.

```
./course map --separate --set markers.ends=place --map-title "Flights - 2026" QF67.kml QF68.kml ...
```

### The legend

A map with references or colours has a legend saying what each line or colour is. By default
it goes in whichever corner covers least of the course, its markers and their labels;
`--legend top-left` (or `top-right`, `bottom-left`, `bottom-right`) puts it there, above the
map's credit in the bottom right, and `--legend none` leaves it out. The legend calls the
course by its file's name unless `--title` names it; a title, or a corner, asks for a legend
even on a map with nothing else in it.

```
./course map hike.fit --colour grade --title "Oia to Fira" --legend bottom-left
```

An activity from Strava is called by its title there. A flight from a flight tracker's file is
called by its flight number and its airports, "NZ111: AKL → SYD", rather than by a file name
such as `NZ111_42c202bf`. The airports are written by their codes unless the style's
`airports` names them -- once, for every map drawn with the style -- so `SYD: Sydney` and
`AKL: Auckland` make it "NZ111: Auckland → Sydney". The map's own idea of the town nearest an
airport is no guide to the city it serves: Auckland's is Big Bay, Bangkok's Ban Khlong Nong
Bon. `legend.flight-title` says how the title is put together, from `{number}` (or the
callsign, for a flight with none), `{callsign}`, `{from}` and `{to}`, `{from-code}` and
`{to-code}`, `{aircraft}` and `{registration}`; `none` calls a flight by its file's name. A
flight whose file lacks a field the title needs is called by its file's name, and `--title`
still names any activity as given.

```
./course map --separate --set airports.SYD=Sydney --set airports.AKL=Auckland NZ111.kml NZ112.kml
./course map --set 'legend.flight-title={number} on {registration}' NZ111.kml
```

### The header

A band above the map can carry a title and a subtitle for the whole map, numbers from the activity
and the weather it was done in, each only when asked for. The band is part of `--height`: the map
is drawn in what it leaves.

```
./course map marathon.fit --map-title "Boston Marathon" --map-subtitle "20 April 2026" \
    --stats auto,power --weather
```

`--map-title auto` takes the course's name, as the legend has it; `--title` still names the course
in the legend. `--stats` takes the numbers in the order given: `distance`, `time`, `moving-time`,
`pace`, `speed`, `ascent`, `descent`, `heart-rate`, `max-heart-rate`, `power`, `cadence` and
`temperature`, or `auto` for distance, time, pace on foot or speed otherwise, ascent and heart rate,
those the course has. Pace and speed are over the time spent moving, a stop left out; power and
temperature read the sensor `--power-source` and `--temperature-source` say. `--weather` adds an
icon of the most significant weather met -- clear, partly cloudy, overcast, fog, drizzle, rain,
snow or a thunderstorm, by day or night -- with the temperatures, the wind and the dew point, as
`summary --weather` says them, and the data's credit. **Fetching it sends the course's area and
hours to Open-Meteo**, once, as summary's does.

A style's `header` can hold the numbers and the weather, for every map drawn with it:

```yaml
header:
  stats: [auto, power]
  weather: true
```

`--stats` replaces the style's numbers for one map, and `--stats none` leaves them out;
`--weather=false` leaves out the weather, and sends nothing. A number the style names that an
activity lacks -- power, on a run without it -- is left out and said so, where one `--stats`
names is refused. With `weather: true` every map drawn with the style sends its activity's area
and hours to Open-Meteo without being asked to on the command line, so look for it in a style
somebody else made. The titles belong to one map and are flags only.

### Colouring by a metric along the course

```
./course map run.fit --colour pace
./course map ride.fit --colour speed
./course map ride.fit --colour elevation
./course map walk.fit --colour grade
./course map hike.fit --colour grade --grade-cap 30
./course map run.fit --colour heart-rate
./course map run.fit --colour power --power-source native
./course map run.fit --colour air-power
./course map run.fit --colour cadence
./course map hilly.fit --colour grade-adjusted-pace
./course map hike.fit --colour temperature
./course map run.fit --colour humidity
```

The metrics are `pace`, `speed`, `grade-adjusted-pace`, `elevation`, `grade`, `heart-rate`, `power`,
`air-power`, `cadence`, `temperature` and `humidity`.

`--colour` colours the course by a metric along it, from blue at its slowest or lowest to red
at its fastest or highest, with a colour bar in the legend giving the pace, speed or height at each
end, in the units asked for. The ends are set by the course itself, with the few most extreme values at each end left
out, so a sprint finish or a standstill does not squeeze the rest into one colour; an even
run or a flat course is shown over at least 5% of its speed either side, or 20 m of height,
rather than spreading the whole ramp over noise. Pace and speed are taken over 30 m either
side of each point; `speed` is the same colouring as `pace`, read the way a cyclist or a
pilot reads it.

`grade` is the slope: red climbing, blue descending, green level in the middle of a scale
that reaches the course's own steepest grade either way -- at least 3%, so level ground is not
painted in the ramp's strongest colours, and at most `--grade-cap` (15% unless told), past
which the ends mean "this steep or steeper" and the legend says so. A mountain hike can be
steeper than 15% for a third of its length; `--grade-cap 30` tells those stretches apart
instead of drawing them all one colour. It is
taken from the elevation smoothed by [fitactivity](https://github.com/wisborg/fitactivity),
tuned to the device's own total ascent and descent where the file has them as videofx and
fitdash tune it, then over 10 m either side of each point: narrower than the 30 m those two
read a grade over, because a map is looked at for the steep pitches and they are short -- a
staircase that drops 8 m in 22 m reads -26% here and -14% over 30 m. Each few pixels of the
line are coloured by the steepest grade in them rather than their average, so a pitch much
shorter than the map can show still stands out at a whole course's zoom. A raw altimeter or
GPS altitude wanders by metres, and a slope taken from it unsmoothed is a saw-tooth of climbs
that were never there.

`heart-rate` and `power` are the recording's own readings, averaged over 30 m either side of
each point by how long each was held, so a power meter's second-to-second swings do not fleck
the line; the scale runs from the course's lowest to its highest, as pace does, and at least
10 beats a minute or 5% of the power either way. Many recordings carry power from two
sensors that disagree by a quarter or more -- a footpod such as Stryd, and the watch's own.
`--power-source` picks which, exactly as it does in videofx and fitdash: `auto` (the default)
the footpod's where there is one and the watch's otherwise, `stryd` or `native` only that
one. The legend and the report say which sensor the colours are.

`air-power` is a Stryd footpod's estimate of the power spent against the air -- mostly
headwind, below zero with the wind behind -- so unlike the rest of a run it depends on which
way the course faces and what shelters it: on a loop run on a windy day one side is red and
the other blue. `cadence` is steps a minute for running, walking and hiking, where a FIT file
counts one leg, and revolutions a minute otherwise, as fitdash shows it. Both are averaged
over 30 m either side, as heart rate and power are.

`grade-adjusted-pace` is the pace as it would be on level ground for the same effort: the pace
times how much more, or less, running at that grade costs than running on the flat, by the
energy cost Minetti and others measured on a treadmill (J Appl Physiol, 2002). A climb at 10%
costs about 1.7 times the flat; a gentle descent costs less, and past about -20% more again.
Pace and grade are taken over the same 30 m either side.

The ends of every scale but grade's leave out the most extreme 5% of the course's ground --
by distance, not by points, so a toilet stop of ten minutes recorded a point a second does
not become the slow end of the pace scale.

`temperature` is the air's where a Stryd footpod measured it, and the watch's own otherwise.
The two are not the same reading: a watch on a wrist reads warm, a few degrees above the
footpod out in the wind, so `--temperature-source` chooses as `--power-source` does --
`auto` (the footpod's if there is one), `stryd`, or `native` -- and the legend says which,
in `°C` or, under `--units imperial` or `--unit temperature=F`, `°F`. `humidity` is a
footpod's alone, FIT having no field of its own for it. Both are taken over 30 m either
side, and shown over at least 4 °C and 10%, so a degree of drift is not drawn as
weather.

Where the file has no value -- no elevation for a stretch, a gap in the recording --
the course is not coloured, and a course without times or without any elevation is refused
rather than drawn in one colour.

### References

```
./course map run.fit --reference other-run.fit --reference official-course.gpx
./course map flight.kml --great-circle
./course map --separate leg1.kml leg2.kml --great-circle=both
```

`--reference` draws another course beside this one for comparison -- any file `course` reads,
repeatable -- and `--great-circle` the shortest way over the globe between the course's start
and finish. Each is dashed, under the course, in a colour of its own, and a legend says which
line is which. The view holds the course and all of them.

With several files, `--great-circle` (or `--great-circle=overall`) is the great circle from the
first start to the last finish, `--great-circle=each` one for each file -- each flight of a
journey against its own shortest way -- and `--great-circle=both` all of them; whether the
files are merged or `--separate`. The value is joined with `=`: after a space it would be
taken for another file.

A reference the course followed is drawn only where the two part -- a closed bridge, a
detour, the stretch a late-started watch never saw -- so the map is not buried under a
second line that says nothing new; the legend says "where the course left it", or
"followed all the way" when there is nothing to draw. `--whole-references` draws them whole
again. A reference the course did not follow, and the great circle, are always drawn whole.

A reference drawn whole is drawn beside the course where the two share a road, as a transit
map draws lines that share a street: in a lane of its own to the right of its direction,
each further reference in a lane outside the last, easing out of its lane where it leaves the
course and back in where it rejoins. A reference that crosses the course is left alone, and
an out-and-back is drawn on both sides of the road, as a bus route is. `--set
reference.beside=false` draws it under the course instead, the course narrowed so the
reference shows along its edges, as before.

References you use often can be stored by name:

```
./course reference add "Rhodes parkrun" run.fit --alias rhodes --from 6m --to 34m
./course reference list
./course map today.fit --reference rhodes
```

A stored reference is the original file, unchanged, with a note of which part of it is the
course -- `--from`/`--to` in time, or `--from-km`/`--to-km` -- kept under `course/references`
in your configuration directory (`--references` for elsewhere).

`reference rename` gives one another name and keeps all else about it, tags and aliases
included. The old name stops finding it unless `--keep-alias` keeps it as an alias; a style's
settings for it, under `references:`, are by name and need the new one:

```
./course reference rename "Rhodes parkrun" "Rhodes parkrun 2026" --keep-alias
```

Tags sort them once there are many:

```
./course reference tag create parkrun
./course reference tag add rhodes parkrun
./course reference list --tag parkrun
./course reference tag list
./course reference tag remove rhodes parkrun
./course reference tag delete parkrun
```

A tag has to be created before a reference can have it, so a mistyped one is refused rather
than becoming a second tag; `Hill reps` and `hill-reps` are the same tag. `reference add` takes
`--tag` too. Several `--tag` to `reference list` list the references that have all of them.
Deleting a tag that references have lists them and asks first (`--yes` answers in advance), then
takes it off them; the references are kept.

Given several runs of one course, `reference add` stores their average, which is a better
line than any one of them and, with times, the pace of a typical run to `--compare` against:

```
./course reference add "Rhodes parkrun" usual.fit parkrun-*.fit --from 6m --to 34m
```

The first file is the course, cropped as `--from`/`--to` say; every other one is matched to
it, so its warm-up and cool-down are left out without cropping. At every 10 m of the course
the reference is the median of where the runs were, and of how long each had taken from the
start -- the median, so a detour one run took, a closed bridge, does not bend the line. Each
run is reported with how closely it followed the average, and one that does not follow the
course is kept with the reference but left out of it. The average is stored as a GPX, and
the runs beside it as they were.

`match` finds where an activity followed stored references -- a parkrun inside a longer run,
both parkruns of a morning, an official race course -- and how closely, with where it
missed the course or left it; `map --reference auto` draws every reference it matched. Its
first line is the run told as the references it followed, in order, each run of repeats once
with its count and a stretch no reference covers as an ellipsis with its length:

```
2x James Park + Balmoral St Loop + Derby Rd Loop → 12x James Park Loop → … 1.00 km → 3x James Park Loop
```

With `--format json` or `yaml` the line is the `chain` field, beside the `matches`.

```
./course match morning.fit
./course map morning.fit --reference auto
```

`--compare` colours the course by how much faster or slower it was than another run of it --
a stored reference or a file -- place by place, from blue (15% slower) to red (15% faster),
and says how far ahead or behind it finished. The two are lined up by where on the course
each was, so a wide corner or a stop does not put them out of step. It needs the other run's
times, so a course file without them will not do.

`compare` says the same in words: split by split along the course, how long each took,
and how far ahead or behind the run was at the end of each, with any stops listed under.

```
./course map today.fit --compare rhodes
./course compare today.fit --reference rhodes --split 0.5
```

`--split` is in the distance unit: half a kilometre here, half a mile with `--units imperial`.

The design and what was measured on real courses are in
[docs/references.md](docs/references.md).

## Units

```
./course compare today.fit --reference rhodes --units imperial
./course map flight.kml --units imperial --unit distance=nm --unit speed=kn
./course map ride.fit --colour speed --unit speed=m/s
```

Every command reads and writes distance, elevation, speed, pace and temperature in metric
unless told otherwise. `--units imperial` changes them all -- miles, feet, mph, min/mi, °F -- and
`--unit QUANTITY=UNIT` changes one, after the system, for the mixtures some activities are
read in: a flight has its altitude in feet, its distance in nautical miles and its speed in
knots. The units are the common ones for each:

| quantity    | units                   |
|-------------|-------------------------|
| `distance`  | `km`, `mi`, `nm`        |
| `elevation` | `m`, `ft`               |
| `speed`     | `km/h`, `mph`, `kn`, `m/s` |
| `pace`      | `min/km`, `min/mi`      |
| `temperature` | `C`, `F`              |

A short distance -- how far a run strayed from its reference in `match` -- is in the
elevation unit, metres or feet. A number given in a distance follows the distance unit:
`--split` for `compare` and `markers.every` for `map` are miles under `--units imperial`.
`--from-km`/`--to-km` stay in kilometres, as their name says, and `--near` in metres.

For a map the units are part of its style, the `units:` group, so a theme can carry them;
`--units` and `--unit` set the same settings. Only what is written for a person changes:
`--format json`, `csv` and `yaml` stay in metres, seconds and kilometres whatever is asked,
so a program reading them reads one thing. The conversions are
[fitactivity's](https://github.com/wisborg/fitactivity/tree/main/units), shared with the tools
that draw the same activities.

## Fetching what the store lacks

Both commands check the store before they read it, and offer to fetch what is missing --
which tells the archive's host where the course went, so it is never done without a yes,
typed or given with `--yes`, and never asked where nobody can answer. The map fetches its
view, and with `--terrain` the view's elevation from Mapterhorn's host, asked about
separately since it is a second host. The summary fetches only what its depth needs: the whole of a local course at street
detail, and for a flight or a long drive just a few kilometres round each end, where the
airports are; the rest is named from country and sea outlines. Declined, both carry on
with what the store holds, and say what that cost.

The plan, and why the work is split between this module, `osmbase` and `fitactivity`, is
in [docs/plan.md](docs/plan.md).

Licensed under the Apache License 2.0; see [LICENSE](LICENSE).
