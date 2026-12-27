package main

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	iofs "io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/image/font"

	"github.com/wisborg/fitactivity/units"
	"github.com/wisborg/osmbase/fetch"
	"github.com/wisborg/osmbase/perspective"
	"github.com/wisborg/osmbase/render"
	"github.com/wisborg/osmbase/slice"
	"github.com/wisborg/osmbase/terrain"

	"github.com/wisborg/course"
	"github.com/wisborg/course/compare"
	"github.com/wisborg/course/mapstyle"
	"github.com/wisborg/course/match"
	"github.com/wisborg/course/routemap"

	"github.com/wisborg/cobrakit/strava"
)

var mapOpts struct {
	out           string
	width, height int
	palette       string
	store         string
	archive       string
	yes           bool
	language      string
	fonts         []string
	references    []string
	greatCircle   string
	whole         bool
	compare       string
	colour        string
	gradeCap      float64
	power         string
	temperature   string
	legend        string
	titles        []string
	separate      bool
	terrain       bool
	contours      bool
	threeD        bool
	shadow        bool
	heading       string
	terrainSource string
	terrainStore  string
	strava        bool
	mapTitle      string
	mapSubtitle   string
	stats         []string
	weather       bool
	start, end    string
}

var mapCmd = &cobra.Command{
	Use:   "map COURSE [COURSE ...]",
	Short: "Draw a course over the map",
	Long: `map draws a course over the map, from an osmbase store on this machine: the
route, its start and finish, and a marker every so many kilometres where the
file recorded distance. A stretch the recording has no fixes for -- a tunnel,
a flight over an ocean -- is dashed, because the straight line across it is
not where the course went.

The view fits the course. When the store lacks the map for it, map offers to
fetch it, which tells the archive's host the area; --yes answers in advance.
Declined, the map is drawn from what the store holds, from shallower tiles or
hatched where it holds nothing.

Names are written in the built-in Go font, and letters it lacks -- Thai,
Indian scripts, Chinese -- in the first of the fonts given with --font, then
of a few common system fonts, that has them. Scripts whose letters join, like
Arabic and Devanagari, come out in real letters but not always joined
properly; --lang en writes names in English wherever the map has them.

--terrain shades the shape of the ground under the map and draws contour
lines, every fifth one labelled with its height; --contours=false leaves the
lines out. The elevation is kept beside the store, and what it lacks for the
view is offered before it is fetched, which tells Mapterhorn's host the area.

--3d draws the map in perspective instead, from a camera in the sky looking
over the course, the ground shaped by its heights: the course, its markers and
references lie on the ground and follow it over hills. A flight is drawn in
the air instead, at its altitude and never below the ground, with its shadow
on the ground under it unless --shadow=false. It needs the terrain, and offers it as --terrain does. The camera takes in the whole course; --heading
says which way it looks, and the view settings of a style its pitch, lens and
how much the hills are exaggerated.

--start and --end draw a section of the course in detail: the view fits the
section, and the rest of the course is drawn thin and grey where it passes
through, so the way it comes and goes is seen without being taken for the
section. Each is a distance along the course (12km, 7.5mi), a time into it
(45m, 1h23m45s, 1:23:45) or a moment with its zone
(2026-08-01T09:03:12+01:00); a bare number is refused, as it could be either.
A distance or a time with a minus counts back from the finish: --start -5km
is the last five kilometres.
Its distance markers count from the course's start, as far apart as suit the
section's length, and a colouring is of the section alone.

A band above the map can carry --map-title and --map-subtitle, --stats from
the activity -- distance, time, pace and the like -- and with --weather an icon
of the weather it was done in, with its temperatures and wind; the band is
part of --height. Each is drawn only when asked for, by its flag or, for the
numbers and the weather, by the style.

The picture carries the map data's credit in its corner, which is what the
data's licence asks of anything drawn from it. With terrain, the elevation's
credit is there too, briefly, and the report prints its full notice, to be
given wherever the picture is published.`,
	Args: cobra.MinimumNArgs(1),
	RunE: runMap,
}

func init() {
	f := mapCmd.Flags()
	f.StringVar(&mapOpts.out, "out", "", "the PNG to write (default: the course's name with .png, in this directory)")
	mapCmd.PersistentFlags().IntVar(&mapOpts.width, "width", 1600, "the picture's width in pixels; the same as --set width=..., and before any --set")
	mapCmd.PersistentFlags().IntVar(&mapOpts.height, "height", 1000, "the picture's height in pixels; the same as --set height=..., and before any --set")
	mapCmd.PersistentFlags().StringVar(&mapOpts.palette, "palette", "light", "the map's colours: light, dark, or outdoors (greener woods and parks, for terrain and 3d); the same as --set palette=..., and before any --set")
	f.StringVar(&mapOpts.store, "store", "", "the osmbase store to draw from (default: osmbase's own)")
	f.StringVar(&mapOpts.archive, "archive", "", "which archive in the store, when it holds several")
	f.BoolVar(&mapOpts.yes, "yes", false, "fetch what the store lacks without asking")
	f.StringVar(&mapOpts.language, "lang", "", "write the map's names in this language where the map has them, e.g. en; default is each place's own")
	f.StringArrayVar(&mapOpts.references, "reference", nil, "a course to draw beside this one for comparison, dashed: a stored reference's name, a FIT, GPX, TCX, KML or KMZ file, or auto for every stored reference the course matched; repeat for several")
	f.StringVar(&referencesDir, "references", "", "the directory stored references are kept in (default: course/references in your configuration directory)")
	mapCmd.PersistentFlags().StringVar(&mapOpts.legend, "legend", "auto", "where the legend goes: top-left, top-right, bottom-left or bottom-right; auto for whichever of them covers least of the course; none for no legend; the same as --set legend.position=..., and before any --set")
	f.StringArrayVar(&mapOpts.titles, "title", nil, "what the legend calls the course (default: its title on Strava, or its file's name); with --separate, once for each activity, in the order given")
	f.BoolVar(&mapOpts.strava, "strava", false, "give a file Strava's title, from your activity there that started when it did; see \"course strava\"")
	f.BoolVar(&mapOpts.separate, "separate", false, "draw several files as separate activities, each in its own colour with its own start and finish, rather than merged into one")
	mapCmd.PersistentFlags().StringVar(&mapOpts.colour, "colour", "none", "colour the course by a metric along it: pace, speed, grade-adjusted-pace, elevation, grade (the slope), heart-rate, power, air-power, cadence, temperature or humidity; the same as --set colouring.by=..., and before any --set")
	mapCmd.PersistentFlags().StringVar(&mapOpts.power, "power-source", "auto", "with --colour power, which power reading when the file carries both a footpod's (Stryd) developer field and the standard FIT power field -- \"auto\" (prefer Stryd, fall back to native), \"stryd\" or \"native\"; the two can disagree, being different sensors")
	mapCmd.PersistentFlags().StringVar(&mapOpts.temperature, "temperature-source", "auto", "with --colour temperature, which temperature when the file carries both a footpod's (Stryd) of the air and the watch's own -- \"auto\" (prefer Stryd, fall back to native), \"stryd\" or \"native\"; a watch on a wrist reads warm")
	mapCmd.PersistentFlags().Float64Var(&mapOpts.gradeCap, "grade-cap", 15, "with --colour grade, the steepest grade the colours tell apart, in per cent either way; steeper takes the end colour")
	f.StringVar(&mapOpts.compare, "compare", "", "colour the course by how much faster or slower it was than another run of it, place by place: a stored reference's name or a file")
	f.BoolVar(&mapOpts.whole, "whole-references", false, "draw every reference whole, even where the course followed it (default: a reference the course followed is drawn only where the two part)")
	f.StringVar(&mapOpts.greatCircle, "great-circle", "", "draw the great circle, dashed -- the shortest way over the globe -- between the course's start and finish (overall, as plain --great-circle does), each file's (--great-circle=each), or both (--great-circle=both)")
	f.Lookup("great-circle").NoOptDefVal = "overall"
	mapCmd.PersistentFlags().BoolVar(&mapOpts.terrain, "terrain", false, "shade the shape of the ground under the map, and draw contour lines; what the terrain store lacks is offered before it is fetched; the same as --set map.terrain=..., and before any --set")
	mapCmd.PersistentFlags().BoolVar(&mapOpts.threeD, "3d", false, "draw the map in perspective from a camera in the sky, the ground shaped by its heights and the course lying over it; needs the terrain, and offers it as --terrain does; the same as --set view.mode=3d, and before any --set")
	mapCmd.PersistentFlags().StringVar(&mapOpts.heading, "heading", "auto", "with --3d, the compass bearing the camera looks along, in degrees, 0 looking north; auto for the one that shows the course largest; the same as --set view.heading=..., and before any --set")
	mapCmd.PersistentFlags().BoolVar(&mapOpts.shadow, "shadow", true, "with --3d, draw a flight's track on the ground under it, thin and grey, where the flight is drawn at its height; --shadow=false for the flight alone; the same as --set view.shadow=..., and before any --set")
	mapCmd.PersistentFlags().BoolVar(&mapOpts.contours, "contours", true, "with --terrain, draw contour lines; --contours=false for the shading alone; the same as --set map.contours=..., and before any --set")
	f.StringVar(&mapOpts.terrainSource, "terrain-source", defaultTerrainSource, "with --terrain, where terrain the store lacks is fetched from, after asking: a host's address, or a directory of its archives")
	f.StringVar(&mapOpts.terrainStore, "terrain-store", "", "with --terrain, where the terrain is kept (default: beside the map's store, its name ending -terrain)")
	f.StringVar(&mapOpts.mapTitle, "map-title", "", "a title for the whole map, in a band above it; auto for the course's name, as the legend has it (--title names the course, in the legend)")
	f.StringVar(&mapOpts.mapSubtitle, "map-subtitle", "", "a line under the map's title, in the band above the map: a date, a place, an event")
	mapCmd.PersistentFlags().StringSliceVar(&mapOpts.stats, "stats", nil, "numbers from the activity in the band above the map, comma-separated or repeated, in the order given: auto (distance, time, pace on foot or speed otherwise, ascent and heart rate, those the course has), "+statNames()+"; none for none, over a style that has some; the same as --set header.stats=[...], and before any --set; power and temperature read the sensor --power-source and --temperature-source say")
	mapCmd.PersistentFlags().BoolVar(&mapOpts.weather, "weather", false, "the weather the course was done in, in the band above the map: an icon of the most significant weather met, the temperatures, the wind and the dew point, from Open-Meteo's model as summary --weather has it; NOTE that fetching it sends the area and hours of the course to open-meteo.com, once; --weather=false for none, over a style that has it; the same as --set header.weather=..., and before any --set")
	f.StringVar(&mapOpts.start, "start", "", "draw only the section of the course from here, in detail: a distance along it (12km, 7.5mi, 3nm), a time into it (45m, 1h23m45s, 1:30, 1:23:45), either with a minus to count back from the finish (-5km is the last five kilometres), or a moment with its zone (2026-08-01T09:03:12+01:00)")
	f.StringVar(&mapOpts.end, "end", "", "draw only the section of the course up to here, in detail; the same forms as --start")
	f.StringArrayVar(&mapOpts.fonts, "font", nil, "a TrueType or OpenType font to write names in when the built-in font lacks their letters; repeat for several")
	root.AddCommand(mapCmd)
}

func runMap(cmd *cobra.Command, args []string) error {
	st, err := buildStyle(cmd)
	if err != nil {
		return err
	}
	set, err := st.Units.Set() // checked by the style
	if err != nil {
		return err
	}
	palette, overlay, err := paletteNamed(st.Palette)
	if err != nil {
		return err
	}
	if err := loadFonts(mapOpts.fonts); err != nil {
		return err
	}
	load := loader(cmd, strava.Fetch{Attach: mapOpts.strava})
	c, err := course.ReadWith(load, args...)
	if err != nil {
		return err
	}
	if len(c.Points) == 0 {
		return errors.New("the course has no positions to draw")
	}
	sec, sectioned, err := sectionFlags(c)
	if err != nil {
		return err
	}
	// What is worked out over what the map is of -- its view, its colours
	// -- is worked out over the section; what is about the activity, over
	// all of it.
	part := c
	if sectioned {
		if mapOpts.separate {
			return errors.New("--start and --end draw a section of one course; merge the files, without --separate")
		}
		part = sec.part(c)
	}
	metric := st.Colouring.By
	if metric == "none" {
		metric = ""
	}
	colours := colourOptions{
		metric: metric, compare: mapOpts.compare,
		gradeCap: st.Colouring.GradeCap, gradeCapGiven: cmd.Flags().Changed("grade-cap"),
		power: st.Colouring.PowerSource, powerGiven: cmd.Flags().Changed("power-source"),
		temperature: st.Colouring.TemperatureSource, temperatureGiven: cmd.Flags().Changed("temperature-source"),
		width: st.Colouring.Width,
		units: set,
	}
	names, err := activityNames(args, mapOpts.titles, mapOpts.separate)
	if err != nil {
		return err
	}
	name := names[0]
	activities := []*course.Course{c}
	if mapOpts.separate {
		if mapOpts.compare != "" {
			return errors.New("--compare compares one run with another; merge the files, without --separate")
		}
		activities = nil
		for _, a := range args {
			one, err := course.ReadWith(load, a)
			if err != nil {
				return err
			}
			if len(one.Points) == 0 {
				return fmt.Errorf("%s has no positions to draw", a)
			}
			activities = append(activities, one)
		}
		if len(activities) > 1 {
			name = fmt.Sprintf("%d activities", len(activities))
		}
	}
	if len(mapOpts.titles) == 0 {
		untitled(names, activities, st)
		if !mapOpts.separate || len(activities) == 1 {
			name = names[0]
		}
	}
	if err := checkColour(c, colours); err != nil {
		return err
	}
	// The band above the map, when one is asked for, is part of the
	// picture's height: the map is drawn in what it leaves.
	sources := statSources{power: powerSources[st.Colouring.PowerSource], temperature: temperatureSources[st.Colouring.TemperatureSource]}
	hdr, err := mapHeader(cmd, c, name, st.Header, set, sources, st.Palette == "dark", cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	top := hdr.layout(st.Width, st.Text.Size, float64(max(st.Width, st.Height))/1000)
	if err := headerRoom(top.height, st.Height); err != nil {
		return err
	}
	st.Height -= top.height
	out := mapOpts.out
	if out == "" {
		out = nameOf(args[0]) + ".png"
		if sectioned {
			out = sectionName(nameOf(args[0]), sec.start, sec.end) + ".png"
		}
	}
	legs := activities
	if !mapOpts.separate && len(args) > 1 && (mapOpts.greatCircle == "each" || mapOpts.greatCircle == "both") {
		// Merged, the files are still the legs a great circle is drawn
		// for each of.
		legs = nil
		for _, a := range args {
			one, err := course.ReadWith(load, a)
			if err != nil {
				return err
			}
			legs = append(legs, one)
		}
	}
	gcs, err := greatCircles(c, legs, mapOpts.greatCircle)
	if err != nil {
		return err
	}
	refs, err := loadReferences(c, mapOpts.references, !mapOpts.whole)
	if err != nil {
		return err
	}
	refs = append(refs, gcs...)

	// A flat map of a course across the antimeridian is drawn turned about
	// the poles, the course in the middle; see seam.go. Compared with
	// another run, the two are matched at their own longitudes, and in 3d
	// the camera looks at the ground's.
	var shift float64
	if st.View.Mode != "3d" && mapOpts.compare == "" {
		if shift = seamShift(append([]*course.Course{part}, activities...), refs); shift != 0 {
			c, part = shiftCourse(c, shift), shiftCourse(part, shift)
			for i := range activities {
				activities[i] = shiftCourse(activities[i], shift)
			}
			refs = shiftRefs(refs, shift)
		}
	}

	// Flat, the view fits the course. In 3d it is the ground the camera
	// sees, out into the haze, as the map to drape over the terrain; the
	// course is drawn into it as onto a flat map, so it lies on the ground.
	// A section's view fits the section alone: a reference going elsewhere
	// is drawn where it crosses it, and does not widen it.
	viewRefs := refs
	if sectioned {
		viewRefs = nil
	}
	threeD := st.View.Mode == "3d"
	var (
		cam     perspective.Camera
		view    render.View
		cropped bool
	)
	// A flight is drawn in 3d at its height; see aloft.go. Its altitudes as
	// recorded frame the camera: the ground under them is read with the
	// terrain, which is fetched for the view the camera sees.
	var recorded []float64
	if threeD {
		recorded = aloftHeights(c, groundOf(nil))
	}
	if threeD {
		aspect := float64(st.Width) / float64(st.Height)
		if recorded != nil {
			cam, err = cameraAloft(st.View, aspect, framed(part, viewRefs), framed(part, nil), recorded[sec.From:sec.To+1])
		} else {
			cam, err = cameraFor(st.View, aspect, framed(part, viewRefs))
		}
		if err != nil {
			return err
		}
		view = cam.MapView(cam.MapBounds(float64(st.Width)/float64(st.Height)), st.Height, 0)
		// The heights are what 3d is drawn from, and shading them as well
		// is what makes their shape read in a still picture.
		st.Map.Terrain = true
	} else {
		view, cropped = render.Fit(extent(part, viewRefs), st.Width, st.Height, maxMapZoom)
	}
	// The views the map under the course is drawn from, at the ground's own
	// longitudes: the view itself, or its two sides of the meridian.
	view, sides := halves(view, shift)
	grounds := viewsOf(sides)
	errw := cmd.ErrOrStderr()
	if cropped {
		fmt.Fprintf(errw, "course: the course is wider than the map at this size; it is drawn cropped\n")
	}
	root := mapOpts.store
	if root == "" {
		if root, err = slice.DefaultRoot(); err != nil {
			return fmt.Errorf("finding the default store: %w; pass --store", err)
		}
	}

	manifest, src, err := tilesIn(root, mapOpts.archive)
	if err != nil {
		return err
	}
	if n, short := mapNeed(root, manifest, src, grounds...); short && offerToFill(cmd.Context(), errw, n, mapOpts.yes) {
		if manifest, src, err = tilesIn(root, mapOpts.archive); err != nil {
			return err
		}
	}
	ts, err := terrainFor(cmd, st, root, grounds...)
	if err != nil {
		return err
	}
	var air *aloft
	if recorded != nil {
		var ground render.HeightSource
		if ts != nil {
			ground = ts.Heights()
		}
		air = newAloft(c, aloftHeights(c, groundOf(ground)))
	}
	if st.Map.Terrain && !st.Map.Contours {
		// Not drawn rather than drawn in no colour: the palette still has
		// one, and this map chooses to leave the lines out.
		palette.Omitted |= render.Roles(render.RoleContour)
	}

	// Everything drawn is scaled with the picture. In 3d the map is larger
	// than the picture, about one of its pixels to one of the picture's
	// where the camera looks, so it is the picture that sets the scale.
	scale := float64(max(view.Width, view.Height)) / 1000
	if threeD {
		scale = float64(max(st.Width, st.Height)) / 1000
	}
	var facing *float64
	if threeD {
		facing = &cam.Heading
	}
	var (
		img *image.RGBA
		res *render.Result
	)
	if threeD {
		img, res, err = basemap(cmd, src, manifest, ts, view, palette, mapLabelSize(st, scale), facing, liftNone)
	} else {
		img, res, err = joinedBasemap(cmd, src, manifest, ts, view, shift, sides, palette, mapLabelSize(st, scale))
	}
	if err != nil {
		return err
	}
	face := faceAt(st.Text.Size * scale)
	inks := routemap.InksFor(palette, overlay)
	look := resolve(st, len(activities), refs, palette, overlay)
	own := inks
	own.Route = look.actInks[0]
	spacing := markerSpacing(st, set)
	marks := markerMarks(st)
	drawing := routemap.SectionDrawing(c, sec.From, sec.To, view, own, look.actLooks[0], spacing, marks, scale)
	// The course's distance markers as drawn, its two ends being the last
	// markers: one under a pin is left out, and not counted.
	markersDrawn := len(drawing.Markers) - 2
	if len(activities) > 1 {
		drawing = routemap.ActivitiesDrawing(activities, view, inks, look.actInks, look.actLooks, spacing, marks, scale)
	}
	var col *colouring
	switch {
	case mapOpts.compare != "":
		col, err = compareWith(c, name, mapOpts.compare, st.Colouring.Width, set, scale, sec)
	case metric != "" && sectioned:
		col, err = colourBy([]*course.Course{part}, name, colours, scale)
	case metric != "":
		col, err = colourBy(activities, name, colours, scale)
	}
	if err != nil {
		return err
	}
	if col != nil {
		// The whole course thin and grey under the colours: it shows
		// where nothing is coloured -- a warm-up outside the stretch
		// compared, a gap in the recording -- and the colours go over it.
		for i := range drawing.Lines {
			// In grey, as translucent as the line's own look made it.
			drawing.Lines[i].Ink = routemap.Translucent(inks.Gap, float64(drawing.Lines[i].Ink.A)/255)
			drawing.Lines[i].Width *= 0.5
			drawing.Lines[i].Halo *= 0.5
		}
		drawing.Gradients = append(drawing.Gradients, col.gradients...)
	}
	if sectioned {
		drawing.Lines = append(routemap.Context(c, sec.From, sec.To, view, own, look.actLooks[0], scale), drawing.Lines...)
	}
	// A flight's line and colours are drawn in the air, over the picture,
	// and its shadow on the ground under them: in a picture looking down at
	// the ground, something high over a place and something on the ground
	// beyond it are at the same point, and the shadow says which.
	var aerial render.Drawing
	if air != nil {
		aerial = render.Drawing{Lines: drawing.Lines, Gradients: drawing.Gradients}
		drawing.Lines, drawing.Gradients = nil, nil
		if st.View.Shadow {
			drawing.Lines = routemap.Faint(c, sec.From, sec.To, view, own, look.actLooks[0], scale)
		}
	}
	drawing = routemap.WithReferences(drawing, refs, look.refInks, look.refLooks, inks.Halo, scale, view, routemap.FromCourse("", c).Points)
	// A legend is drawn when there is more than the course to tell apart,
	// or when one was asked for by name or place; never with --legend none.
	// On a flat map its corner is chosen now, from the drawing, so that the
	// places' labels can be kept out from under it; in 3d it is chosen from
	// the picture.
	lg := legendFor(st, refs, col, names, name, look, len(activities), face, scale, creditOf(manifest, res))
	if lg.wanted && !threeD {
		corner := lg.corner
		if corner == "auto" {
			// What the legend would hide: the course, its markers and
			// labels and references, drawn again on nothing.
			bare := image.NewRGBA(img.Bounds())
			if err := render.Draw(bare, view, drawing, face); err != nil {
				return err
			}
			corner = quietestCorner(bare, lg.size, lg.margin, lg.credit)
		}
		lg.plate = legendPlate(img.Bounds(), lg.size, corner, lg.margin, lg.credit)
	}
	// Several activities' places, close together on a map of the world,
	// are labelled where their words clear one another and the legend. In
	// 3d the markers stand on the picture, where a flat map's pixels are not.
	if len(activities) > 1 && !threeD {
		drawing = routemap.PlaceLabels(drawing, view, face, lg.plate)
	}
	// In 3d the lines are draped, so they follow the ground, but the
	// markers stand upright on the picture: lying on the ground, a label in
	// the distance or on a slope is squashed past reading.
	draped := drawing
	if threeD {
		draped.Markers = nil
	}
	if err := render.Draw(img, view, draped, face); err != nil {
		return err
	}
	var pic *perspective.Picture
	if threeD {
		var heights render.HeightSource = perspective.Level
		if ts != nil {
			heights = ts.Heights()
		}
		pic, err = perspective.Render(
			perspective.Scene{Map: img, View: view, Heights: heights, Exaggeration: st.View.Exaggeration, Step: perspective.StepFor(view)},
			cam, perspective.Options{Width: st.Width, Height: st.Height},
		)
		if err != nil {
			return err
		}
		if res != nil {
			pic.DrawPlaceNames(res.PointLabels, palette)
		}
		if air != nil {
			drawAloft(pic, aerial, air)
			render.DrawMarkers(pic.Image, drawing.Markers, air.locate(pic), face)
		} else {
			pic.DrawMarkers(drawing.Markers, face)
		}
		img = pic.Image
	}
	if lg.wanted && lg.plate.Empty() {
		corner := lg.corner
		if corner == "auto" {
			// What the legend would hide: the course and references where
			// they are seen in 3d.
			bare := image.NewRGBA(img.Bounds())
			locate := pic.Locate
			if air != nil {
				locate = air.locate(pic)
			}
			seenOn(bare, locate, framed(c, nil), max(2, int(4*scale)))
			seenOn(bare, pic.Locate, framed(&course.Course{}, refs), max(2, int(4*scale)))
			corner = quietestCorner(bare, lg.size, lg.margin, lg.credit)
		}
		lg.plate = legendPlate(img.Bounds(), lg.size, corner, lg.margin, lg.credit)
	}
	if lg.wanted {
		drawLegend(img, lg.entries, face, scale, lg.plate)
	}
	render.DrawCredit(img, creditOf(manifest, res), face)
	img = withHeader(img, top)
	if err := writePNG(out, img); err != nil {
		return err
	}
	var camera string
	if threeD {
		camera = cameraLine(cam, st.View, set)
		if air != nil {
			camera += fmt.Sprintf("; the flight at its height, up to %s", short(slices.Max(air.hs[sec.From:sec.To+1]), set))
			if st.View.Shadow {
				camera += ", its shadow on the ground"
			}
		}
	}
	var section string
	if sectioned {
		section = sec.line(c, set)
	}
	writeMapReport(cmd.OutOrStdout(), out, c, img.Bounds().Size(), section, camera, res, st.Map.Terrain, markersDrawn, spacing.Every < 0)
	if col != nil {
		fmt.Fprintln(cmd.OutOrStdout(), col.report)
	}
	writeMissing(errw)
	return nil
}

// maxMapZoom is the deepest a course's map is fitted at. The public tile
// builds stop at 15; a lap of a park fitted there is a small loop in four
// kilometres of town, and vector tiles drawn deeper are sharp, only emptier.
// The fetch offer still asks for no deeper than the archive has.
const maxMapZoom = 18

// room is the ground left round a course beyond render.Fit's own margin, as a
// fraction of its size each side, so a start or finish at the edge of the
// course has space for its label.
const room = 0.05

func paletteNamed(name string) (render.Palette, render.Overlay, error) {
	switch name {
	case "light":
		return render.LightPalette(), render.LightOverlay(), nil
	case "dark":
		return render.DarkPalette(), render.DarkOverlay(), nil
	case "outdoors":
		return render.OutdoorsPalette(), render.OutdoorsOverlay(), nil
	}
	return render.Palette{}, render.Overlay{}, fmt.Errorf("--palette %q is not light, dark or outdoors", name)
}

// nameOf is a file's name without its directory or extension: what a course
// read from it is called on a map.
func nameOf(path string) string {
	return strava.Stem(path)
}

// loadReferences reads the references to draw beside c: each one given, a
// file if there is one by that name and a stored reference otherwise, and
// the great circle between c's ends when asked for.
//
// A file first, because a path is unambiguous and a name is only a name: a
// reference stored as "run.gpx" should not stop the file run.gpx being
// drawn.
//
// When apart is set, a reference the course followed is drawn only where the
// two part; one it did not follow is drawn whole, since all of it is
// different.
func loadReferences(c *course.Course, names []string, apart bool) ([]routemap.Reference, error) {
	var refs []routemap.Reference
	for _, n := range names {
		if n == "auto" {
			found, err := matchedReferences(c, apart)
			if err != nil {
				return nil, err
			}
			refs = append(refs, found...)
			continue
		}
		name, rc, err := resolveCourse(n)
		if err != nil {
			return nil, fmt.Errorf("--reference %w", err)
		}
		r := routemap.FromCourse(name, rc)
		if apart {
			if m, ok := bestMatch(match.Find(c, []match.Reference{{Name: name, Course: rc}}, match.Options{}), name); ok {
				r = routemap.Followed(name, rc, m)
			}
		}
		refs = append(refs, r)
	}
	return refs, nil
}

// greatCircles are the great circles --great-circle asks for: overall, the
// one from the course's start to its finish; each, one for each leg -- each
// file, two flights' two great circles rather than one from the first
// take-off to the last landing; both, all of them. A leg that ends where it
// started has none and is passed over; asking for great circles and getting
// none at all is refused, rather than drawing a map without what was asked
// for. One leg is the whole course, and its great circle is drawn once.
func greatCircles(c *course.Course, legs []*course.Course, mode string) ([]routemap.Reference, error) {
	if mode == "" {
		return nil, nil
	}
	if mode != "overall" && mode != "each" && mode != "both" {
		return nil, fmt.Errorf("--great-circle=%s: use overall, each or both", mode)
	}
	var out []routemap.Reference
	if mode != "each" || len(legs) < 2 {
		if gc, ok := routemap.GreatCircle(c); ok {
			out = append(out, gc)
		}
	}
	if mode != "overall" && len(legs) > 1 {
		for i, l := range legs {
			if gc, ok := routemap.GreatCircle(l); ok {
				gc.Name = fmt.Sprintf("Great circle %d", i+1)
				out = append(out, gc)
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("--great-circle: the course ends where it started, and has no great circle")
	}
	return out, nil
}

// colouring is a course coloured by a value along it -- its pace, its
// height, its time against another run -- as the map draws it: the lines,
// the legend's name and colour bar, and a line for the report.
type colouring struct {
	gradients []render.Gradient
	legend    string
	ramp      ramp
	report    string
}

// compareRamp is how far the colours reach: 15% faster is red, 15% slower
// blue. Enough for a parkrun run hard against one jogged; a hill or a stop
// goes past it and is simply at the end of the scale.
var compareRamp = ramp{
	scale: render.Scale{Min: math.Log(1 / 1.15), Max: math.Log(1.15)},
	low:   "15% slower",
	high:  "15% faster",
}

// compareAround is how far either side of a point its pace is compared
// over, in metres: a few GPS fixes, so one fix out of place does not
// colour the course on its own.
const compareAround = 30

// compareWith colours c against the run name names. How finely is the
// drawing's to decide, from the view.
//
// On a map of a section, the colours are the section's: the comparison is of
// the whole run, as a section is too short a stretch to find the reference
// by, and the colours stop where the section does.
func compareWith(c *course.Course, courseName, name string, width float64, u units.Set, scale float64, sec section) (*colouring, error) {
	refName, ref, err := resolveCourse(name)
	if err != nil {
		return nil, fmt.Errorf("--compare %w", err)
	}
	p, err := compare.Against(c, ref, match.Options{})
	if err != nil {
		return nil, fmt.Errorf("--compare %s: %w", refName, err)
	}
	from, to := c.Points[sec.From].Elapsed, c.Points[sec.To].Elapsed
	var pts []render.Coord
	var faster []float64
	for j, f := range p.Faster(compareAround) {
		if w := p.Where[j]; w.Elapsed >= from && w.Elapsed <= to {
			pts = append(pts, render.Coord{Lat: w.Lat, Lon: w.Lon})
			faster = append(faster, f)
		}
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("--compare %s: the run did not follow it in this section", refName)
	}
	last := len(p.Run) - 1
	return &colouring{
		gradients: []render.Gradient{routemap.Gradient(pts, faster, compareRamp.scale, width, scale)},
		legend:    courseName + " against " + refName,
		ramp:      compareRamp,
		report:    fmt.Sprintf("%-10s against %s, %s of it: %s", "compared", refName, distance(float64(last)*p.Step, u), gapText(p.Gap(last))),
	}, nil
}

// gapText is the gap at the end of a comparison, in words.
func gapText(gap time.Duration) string { return gapWords(gap) + " at the end" }

// resolveCourse is the course a reference names: a file if there is one by
// that name -- a path is unambiguous, and a reference stored as "run.gpx"
// should not stop the file run.gpx being read -- and a stored reference
// otherwise. The name returned is the one to show it by.
func resolveCourse(n string) (string, *course.Course, error) {
	if info, err := os.Stat(n); err == nil && !info.IsDir() {
		c, err := course.Read(n)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", n, err)
		}
		if len(c.Points) < 2 {
			return "", nil, fmt.Errorf("%s has no line", n)
		}
		return nameOf(n), c, nil
	}
	s, err := openReferences()
	if err != nil {
		return "", nil, err
	}
	m, err := s.Find(n)
	if err != nil {
		return "", nil, fmt.Errorf("%s: no such file, and %w", n, err)
	}
	c, err := m.Course()
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", n, err)
	}
	return m.Name, c, nil
}

// matchedReferences are the stored references the course matched, each once
// however often it was matched, for --reference auto: drawn where the course
// parted from them when apart is set, and whole otherwise.
func matchedReferences(c *course.Course, apart bool) ([]routemap.Reference, error) {
	stored, err := matchReferences(nil)
	if err != nil {
		return nil, err
	}
	ms := match.Find(c, stored, match.Options{})
	var out []routemap.Reference
	for _, r := range stored {
		m, ok := bestMatch(ms, r.Name)
		switch {
		case !ok:
		case apart:
			out = append(out, routemap.Followed(r.Name, r.Course, m))
		default:
			out = append(out, routemap.FromCourse(r.Name, r.Course))
		}
	}
	// In the order the course reached them, as before: a legend reads
	// down the morning.
	sort.SliceStable(out, func(i, j int) bool { return firstMatch(ms, out[i].Name) < firstMatch(ms, out[j].Name) })
	return out, nil
}

// bestMatch is the match with name that covered most of it: when a course
// followed a reference twice, the pass that parted from it least.
func bestMatch(ms []match.Match, name string) (match.Match, bool) {
	var best match.Match
	found := false
	for _, m := range ms {
		if m.Reference == name && (!found || m.Coverage > best.Coverage) {
			best, found = m, true
		}
	}
	return best, found
}

// firstMatch is where along the course the first match with name starts.
func firstMatch(ms []match.Match, name string) float64 {
	for _, m := range ms {
		if m.Reference == name {
			return m.From
		}
	}
	return math.Inf(1)
}

// extent is the rectangle the course and its references cover -- a reference
// that goes where the course did not is on the picture too -- with a few
// hundred metres round a course that stands still, one fix or a treadmill's
// worth of the same one, so it is a place on a map and not a point at zoom 15.
func extent(c *course.Course, refs []routemap.Reference) render.Bounds {
	b := render.Bounds{West: 180, South: 90, East: -180, North: -90}
	for _, p := range c.Points {
		b.West, b.East = min(b.West, p.Lon), max(b.East, p.Lon)
		b.South, b.North = min(b.South, p.Lat), max(b.North, p.Lat)
	}
	for _, r := range refs {
		for _, piece := range r.Drawn() {
			for _, p := range piece {
				b.West, b.East = min(b.West, p.Lon), max(b.East, p.Lon)
				b.South, b.North = min(b.South, p.Lat), max(b.North, p.Lat)
			}
		}
	}
	if course.Metres(b.South, b.West, b.North, b.East) < 500 {
		const pad = 0.003
		b.West, b.East, b.South, b.North = b.West-pad, b.East+pad, b.South-pad, b.North+pad
	}
	dx, dy := (b.East-b.West)*room, (b.North-b.South)*room
	b.West, b.East = max(b.West-dx, -180), min(b.East+dx, 180)
	b.South, b.North = max(b.South-dy, -85), min(b.North+dy, 85)
	return b
}

// tilesIn is the store's archive, when it has one: a nil source is a store
// with no map, which the offer can fill.
func tilesIn(root, archive string) (slice.Manifest, *slice.Source, error) {
	st, err := slice.Open(root)
	if errors.Is(err, iofs.ErrNotExist) {
		return slice.Manifest{}, nil, nil
	}
	if err != nil {
		return slice.Manifest{}, nil, fmt.Errorf("opening the store at %s: %w", root, err)
	}
	sources, err := st.Sources()
	if err != nil {
		return slice.Manifest{}, nil, err
	}
	if len(sources) == 0 {
		return slice.Manifest{}, nil, nil
	}
	m, err := chooseSource(root, sources, archive)
	if err != nil {
		return m, nil, err
	}
	src, err := st.Source(m.ID)
	return m, src, err
}

// mapNeed is what the store lacks for the view, at the zoom it will be drawn
// at -- no deeper than the archive the store was filled from goes.
func mapNeed(root string, m slice.Manifest, src *slice.Source, views ...render.View) (need, bool) {
	z, _, err := views[0].Zoom()
	if err != nil {
		return need{}, false
	}
	n := need{root: root, archive: m.Source, zoom: z, why: "to draw this map"}
	for _, v := range views {
		n.areas = append(n.areas, boundsOf(v))
	}
	if src == nil {
		return n, true
	}
	n.zoom = fetch.DrawnZoom(src, z)
	for _, b := range n.areas {
		held, wanted, err := src.HeldAt(b, n.zoom)
		if err != nil {
			return need{}, false
		}
		n.held, n.wanted = n.held+held, n.wanted+wanted
	}
	if n.held >= n.wanted {
		return need{}, false
	}
	n.why = "this map needs"
	return n, true
}

// basemap is the map under the course. With no map to draw from, it is the
// palette's background: a course over nothing is still a picture of the
// course, and the report says there was no map.
//
// facing, for a map to be draped, is the camera's heading: the names of
// places are taken off the map into the result's PointLabels, to be stood
// upright on the picture -- lying on a slope they are stretched across it --
// and the names along streets and contours, which stay on the ground, are
// turned to read upright for the camera rather than for a north-up reader.
// Nil for a flat map.
//
// lift takes names off the map into the result instead, for a caller
// joining it to the view beside it: see seam.go.
func basemap(cmd *cobra.Command, src *slice.Source, m slice.Manifest, ts *terrain.Store, v render.View, p render.Palette, labelSize float64, facing *float64, lift lifting) (*image.RGBA, *render.Result, error) {
	blank := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, v.Width, v.Height))
		draw.Draw(img, img.Bounds(), image.NewUniform(p.Background), image.Point{}, draw.Src)
		return img
	}
	if src == nil {
		return blank(), nil, nil
	}
	o := render.Options{
		Style: render.BasemapStyle(), Palette: p, Attribution: m.Attribution, Language: mapOpts.language,
		LabelFace: faceAt(labelSize), LabelFaceFor: func(s float64) font.Face { return faceAt(labelSize * s) },
	}
	if facing != nil {
		o.LiftPointLabels, o.LabelsFacing = true, *facing
	}
	switch lift {
	case liftPlaces:
		o.LiftPointLabels = true
	case liftAll:
		o.LiftLabels = true
	}
	if ts != nil {
		z, _, err := v.Zoom()
		if err != nil {
			return nil, nil, err
		}
		short, full, err := ts.Credit(boundsOf(v), z)
		if err != nil {
			return nil, nil, err
		}
		o.Terrain, o.TerrainAttribution, o.TerrainNotice = ts.Heights(), short, full
	}
	r, err := render.New(src, o)
	if err != nil {
		return nil, nil, err
	}
	res, err := r.Render(cmd.Context(), v)
	if errors.Is(err, render.ErrNoCoverage) {
		return blank(), nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return res.Image, res, nil
}

// writePNG writes to a temporary name and renames, so an interrupted write
// never leaves half a picture under the name asked for.
func writePNG(path string, img image.Image) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := png.Encode(tmp, img); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// creditOf is the credit the picture carries: what the render owed, the
// terrain's included when there was terrain, or the store's own when there
// was no map to render.
func creditOf(m slice.Manifest, res *render.Result) string {
	if res != nil {
		return res.Attribution
	}
	return m.Attribution
}

func boundsOf(v render.View) slice.Bounds {
	return slice.Bounds{West: v.Bounds.West, South: v.Bounds.South, East: v.Bounds.East, North: v.Bounds.North}
}

// section is the stretch of the course the map is of, as section.line says
// it, and camera where a 3d map was seen from, as cameraLine says it; each
// empty where there is none.
func writeMapReport(w io.Writer, out string, c *course.Course, size image.Point, section, camera string, res *render.Result, terrainAsked bool, markers int, noneAsked bool) {
	fmt.Fprintf(w, "%-10s %s, %d by %d\n", "map", out, size.X, size.Y)
	if section != "" {
		fmt.Fprintf(w, "%-10s %s\n", "section", section)
	}
	if camera != "" {
		fmt.Fprintf(w, "%-10s %s\n", "view", camera)
	}
	if res == nil {
		fmt.Fprintf(w, "%-10s none: the store holds nothing of this view, so the course is drawn on a blank ground\n", "basemap")
	} else {
		fmt.Fprintf(w, "%-10s zoom %.1f, %.0f%% covered", "basemap", res.ContinuousZoom, 100*res.Covered)
		if res.Overzoomed > 0 {
			fmt.Fprintf(w, ", %.0f%% from shallower tiles", 100*res.Overzoomed)
		}
		fmt.Fprintln(w)
	}
	switch {
	case res != nil && res.TerrainCovered > 0:
		fmt.Fprintf(w, "%-10s %.0f%% of the map, from zoom %d", "terrain", 100*res.TerrainCovered, res.TerrainZoom)
		if res.ContourInterval > 0 {
			fmt.Fprintf(w, "; contours every %g m, labelled every %g m", res.ContourInterval, 5*res.ContourInterval)
		}
		fmt.Fprintln(w)
	case terrainAsked && res != nil && camera != "":
		fmt.Fprintf(w, "%-10s none: the terrain store holds none of this view, so the ground is drawn level and not shaded\n", "terrain")
	case terrainAsked && res != nil:
		fmt.Fprintf(w, "%-10s none: the terrain store holds none of this view, so the ground is not shaded\n", "terrain")
	}
	switch {
	case markers == 1:
		fmt.Fprintf(w, "%-10s 1 distance marker\n", "markers")
	case markers > 0:
		fmt.Fprintf(w, "%-10s %d distance markers\n", "markers", markers)
	case !measured(c):
		fmt.Fprintf(w, "%-10s none: the file records no distance\n", "markers")
	case noneAsked:
		fmt.Fprintf(w, "%-10s none, as the style asks\n", "markers")
	}
	// The elevation's full notice, which the picture's own credit only
	// points to: owed by whoever publishes the picture, so it is printed
	// where they read it, as one line to copy into a caption.
	if res != nil && res.TerrainNotice != "" {
		fmt.Fprintf(w, "\nThe map credits its elevation briefly. Wherever you publish it, give this notice with it:\n%s\n", res.TerrainNotice)
	}
}

func measured(c *course.Course) bool {
	for _, p := range c.Points {
		if !p.HasDistance {
			return false
		}
	}
	return len(c.Points) > 0
}

// legend is the map's legend: whether one is drawn, what it says, its size
// and the corner asked for, and once placed, its plate.
type legend struct {
	wanted         bool
	entries        []entry
	size           image.Point
	margin, credit int
	corner         string
	plate          image.Rectangle
}

// legendFor is the legend of a map of n activities named names, or of the
// course name, with refs and col, in the style's corner.
func legendFor(st mapstyle.Style, refs []routemap.Reference, col *colouring, names []string, name string, look drawn, n int, face font.Face, scale float64, credit string) legend {
	position := st.Legend.Position
	asked := len(mapOpts.titles) > 0 || (position != "auto" && position != "none")
	lg := legend{corner: position}
	if !(len(refs) > 0 || col != nil || asked || n > 1) || position == "none" {
		return lg
	}
	lg.wanted = true
	switch {
	case col == nil && n > 1:
		// Numbered as their starts and finishes are on the map.
		for i := 0; i < n; i++ {
			lg.entries = append(lg.entries, entry{name: fmt.Sprintf("%d  %s", i+1, names[i]), ink: look.actInks[i], pattern: look.actLooks[i].Pattern})
		}
	case col == nil:
		lg.entries = append(lg.entries, entry{name: name, ink: look.actInks[0], pattern: look.actLooks[0].Pattern})
	default:
		lg.entries = append(lg.entries, entry{name: col.legend, ramp: &col.ramp})
	}
	for i, r := range refs {
		name := r.Name
		switch {
		case r.Follows && len(r.Apart) == 0:
			name += ", followed all the way"
		case r.Follows:
			name += ", where the course left it"
		}
		lg.entries = append(lg.entries, entry{name: name, ink: look.refInks[i], pattern: look.refLooks[i].Pattern})
	}
	lg.size, lg.margin = legendSize(lg.entries, face, scale), metricsFor(face, scale).pad
	lg.credit = creditSpace(credit, face, lg.margin)
	return lg
}
