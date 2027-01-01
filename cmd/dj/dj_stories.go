package main

import "github.com/morsecodemedia/dj-morsecode/internal/metadata"

// Each key identifies the studio recording discussed by the linked episode.
var djStories = map[string]metadata.TrackNote{
	"d4e0a590-e461-499a-8f62-b595b6c65ada": {
		Text:   "Peter Buck brought the mandolin to the writing sessions. Peter Holsapple joined when the band recorded the track.",
		Source: "Peter Buck interview, Salon",
		URL:    "https://www.salon.com/2016/12/17/peter-buck-chimes-looking-back-at-r-e-ms-out-of-time-and-losing-our-religion/",
	},
	"15e883d4-a77c-4bc8-aa2b-42209946b42e": { // Peggy Lee — Fever (1958)
		Text:   "Peggy Lee wrote extra verses for her sparse take on Little Willie John’s hit.",
		Source: "Peggy Lee interview",
		URL:    "https://www.peggylee.com/thirty-years-of-fever/",
	},
	"c7f49e89-1368-4e97-8a59-9829b59e7bb5": { // The Dream Academy — Life in a Northern Town
		Text:   "Nick Laird-Clowes wrote the song on a guitar that had belonged to Nick Drake, then dedicated it to him.",
		Source: "The Guardian",
		URL:    "https://www.theguardian.com/culture/2024/apr/08/nick-drakes-dream-academy-life-in-a-northern-town-paul-simon",
	},
	"41b23437-5d4e-48ca-acf9-a565fdf04422": { // Juanes — La camisa negra
		Text:   "Juanes started writing this at his mother’s dining table in Medellín.",
		Source: "Juanes on La Nave, via Cadena Dial",
		URL:    "https://www.cadenadial.com/2026/del-origen-de-la-camisa-negra-a-su-lucha-contra-la-depresion-el-juanes-mas-intimo-y-transparente-461036.html/amp",
	},
	"7563cdc1-4fc1-4c94-a846-5029b81e9f37": { // Semisonic — Closing Time
		Text:   "The producer used a rehearsal recording as his template, right down to the piano part.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/semisonic",
	},
	"37c3ca42-5737-4f68-8679-6940983733bb": { // The Killers — Rut
		Text:   "Brandon Flowers wrote this on the upright piano he bought for his kids.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/the-killers",
	},
	"259f2ce9-e3a6-47f1-9c55-199d74d63661": { // R.E.M. — Try Not to Breathe
		Text:   "Michael Stipe drew on memories of his grandmother Laura when he wrote the lyrics.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/rem",
	},
	"f0b167f5-1456-4d8f-8216-532e30617c37": { // beabadoobee — Coming Home
		Text:   "Beabadoobee started writing this song while homesick during a break on Taylor Swift’s tour.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/beabadoobee",
	},
	"e6def49c-c92d-4f94-a842-ab38f0b14e52": { // The Postal Service — The District Sleeps Alone Tonight
		Text:   "Jimmy Tamborello turned Jenny Lewis’s backing vocals into a loop by accident.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/the-postal-service",
	},
	"66908b7f-050f-4e8d-82b0-a768a3d80c63": { // Fleetwood Mac — Go Your Own Way
		Text:   "Lindsey Buckingham suggested a Rolling Stones drum pattern, and Mick Fleetwood made it his own.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/fleetwood-mac",
	},
	// From Demo to Record. IDs refer to the album recordings.
	"d836830d-fb62-41b1-bc2a-fc899d1c99cc": {
		Text:   "Sub Pop released James Mercer’s demo as a single before he made this album version in his Albuquerque apartment.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/the-shins",
	},
	"6d2a3c6b-bc24-46b2-bdac-2a39fae954a1": {
		Text:   "Ben Gibbard sang against a riff he had written on a Fender Mustang, and the two parts became the song’s melody.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/death-cab-for-cutie",
	},
	"576b93a0-74ab-4b53-bb19-aa3da3c783da": {
		Text:   "Adam Granduciel found the first two chords while playing guitar beside his six-week-old son.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/the-war-on-drugs",
	},
	// Recorded Together.
	"ba930f88-6c26-4ca1-9c94-c466feb80798": {
		Text:   "Ariel Rechtshaid heard Ezra Koenig’s guitar part and suggested doubling it in harmony. He also helped map the arrangement.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/vampire-weekend",
	},
	"a1703857-b739-4bba-9842-5d1390c1cbf3": {
		Text:   "Bryan Devendorf’s drum part gave the band a direction for the song. Matt Berninger wanted the opening snare to drive it forward.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/the-national",
	},
	"d12fbc3d-87d8-4bcb-920a-5b3914c7a8f5": {
		Text:   "Robin Pecknold built the chorus choir from hundreds of recordings sent by Instagram followers.",
		Source: "The Ringer",
		URL:    "https://www.theringer.com/2020/09/28/music/robin-pecknold-fleet-foxes-shore-interview-new-album",
	},
	"276942c0-bbad-4e14-ac8e-6be5154c2d1a": {
		Text:   "Ben Gibbard and Jimmy Tamborello were already jokingly calling this the hit while they made the album by trading recordings between Washington and California.",
		Source: "Sub Pop label archive",
		URL:    "https://www.subpop.com/artists/the_postal_service/",
	},
	"456133fb-97d3-4572-b7b8-e4d57a8fa175": {
		Text:   "Paul Rigby plays electric 12-string, while Neko Case sings and plays tambourine. The label credits sessions at Wavelab and Seaside Lounge.",
		Source: "ANTI- track credits",
		URL:    "https://www.anti.com/releases/middle-cyclone/tracks/people-got-a-lotta-nerve/",
	},
	"81d53b65-6f7b-4b9f-86c9-2864536fde34": {
		Text:   "Jim O’Rourke mixed the album version at Soma E.M.S. after contributing additional engineering.",
		Source: "Nonesuch album credits",
		URL:    "https://www.nonesuch.com/albums/yankee-hotel-foxtrot",
	},
	"9aa2be7b-8fb0-4187-bce4-9bb4e84815fc": { // New Order — Blue Monday (original 12-inch)
		Text:   "New Order began with an instrumental they hoped could play by itself after the band walked offstage.",
		Source: "Peter Hook and Gillian Gilbert, Song Exploder",
		URL:    "https://songexploder.net/wp-content/uploads/2023/05/Song-Exploder-New-Order-Transcript.pdf",
	},
	"883821fc-9bbc-4e04-be79-b4b12c4c4a4e": { // Tracy Chapman — Fast Car (1988 album recording)
		Text:   "Tracy Chapman started with the guitar melody and wrote most of the song in one late-night session.",
		Source: "Tracy Chapman interview for the Library of Congress",
		URL:    "https://www.about-tracy-chapman.net/library-of-congress-picks-tracy-chapmans-debut-album-for-the-national-recording-registry/",
	},
	"4203240e-57fe-4beb-a299-21dc8f04cf45": { // The Cranberries — Dreams (original studio recording)
		Text:   "Mike Mahoney contributed backing vocals and additional sounds to the album recording.",
		Source: "Island album liner notes, archived by Cranberries World",
		URL:    "https://cranberriesworld.com/music/discography/everybody-else-is-doing-it-so-why-cant-we/",
	},
	"c181fb92-5699-43ee-9f6e-c7ddc338aea3": { // The Cranberries — Linger (album version)
		Text:   "The opening with guitar, strings and Dolores O’Riordan’s humming was already part of the demo arrangement.",
		Source: "Stephen Street and Noel Hogan, Sound On Sound",
		URL:    "https://www.soundonsound.com/techniques/classic-tracks-cranberries-linger",
	},
}

// These facts refer to the same confirmed recordings as their lead notes.
var additionalDJStories = map[string][]metadata.TrackNote{
	"4203240e-57fe-4beb-a299-21dc8f04cf45": {
		{Text: "The single arrived before the debut album. Producer Stephen Street recalled that Island postponed the album after early reviews had already gone out.", Source: "Stephen Street, Life of the Record", URL: "https://lifeoftherecord.com/the-cranberries-notes"},
	},
	"c181fb92-5699-43ee-9f6e-c7ddc338aea3": {
		{Text: "The band asked to work with Stephen Street after signing to Island because they admired his work with the Smiths.", Source: "Noel Hogan, The Guardian", URL: "https://www.theguardian.com/music/2017/may/08/the-cranberries-how-we-made-linger-dolores-oriordan-noel-hogan"},
		{Text: "The album version was recorded at Windmill Lane in Dublin and mixed at Maison Rouge in London.", Source: "MusicBrainz album recording credits", URL: "https://musicbrainz.org/release/4352d3f2-d530-34f8-b680-68d29995943e"},
	},
	"9aa2be7b-8fb0-4187-bce4-9bb4e84815fc": {
		{Text: "Peter Hook played the bass part on a six-string instrument tuned an octave below a guitar.", Source: "Peter Hook, Song Exploder", URL: "https://songexploder.net/wp-content/uploads/2023/05/Song-Exploder-New-Order-Transcript.pdf"},
		{Text: "The band sent Bernard Sumner’s vocal through spring reverb, then recorded the result back through a speaker.", Source: "Peter Hook, Song Exploder", URL: "https://songexploder.net/wp-content/uploads/2023/05/Song-Exploder-New-Order-Transcript.pdf"},
	},
	"883821fc-9bbc-4e04-be79-b4b12c4c4a4e": {
		{Text: "Elektra credits Chapman with acoustic guitar, electric guitar, and percussion. Ed Black played steel guitar.", Source: "Elektra Records track credits", URL: "https://www.youtube.com/watch?v=IJ8i49EqgYI"},
		{Text: "The Library of Congress selected the 1988 debut album, including this lead single, for the National Recording Registry in 2025.", Source: "Library of Congress, National Recording Registry", URL: "https://www.loc.gov/programs/national-recording-preservation-board/recording-registry/registry-by-induction-years/2025/"},
	},
	"259f2ce9-e3a6-47f1-9c55-199d74d63661": {
		{Text: "Peter Buck started this song on a dulcimer while experimenting with instruments beyond electric guitar.", Source: "Mike Mills, Song Exploder", URL: "https://songexploder.net/transcripts/rem-transcript.pdf"},
		{Text: "Mike Mills designed the organ part as a conversation between his right and left hands.", Source: "Mike Mills, Song Exploder", URL: "https://songexploder.net/transcripts/rem-transcript.pdf"},
	},
	"37c3ca42-5737-4f68-8679-6940983733bb": {
		{Text: "Producer Jacknife Lee altered Brandon Flowers’s own voice to create the feminine-sounding vocal at the start.", Source: "Brandon Flowers, Song Exploder", URL: "https://songexploder.net/transcripts/the-killers-transcript.pdf"},
		{Text: "Ronnie Vannucci overdubbed extra toms to give the ending enough weight to match the growing group vocals.", Source: "Ronnie Vannucci, Song Exploder", URL: "https://songexploder.net/transcripts/the-killers-transcript.pdf"},
	},
	"f0b167f5-1456-4d8f-8216-532e30617c37": {
		{Text: "The album sessions for this song took place at Shangri-La in Malibu with Jacob Bugden and producer Rick Rubin.", Source: "Song Exploder", URL: "https://songexploder.net/beabadoobee"},
		{Text: "Trumpeter CJ Camerieri recorded harmonies against his own muted trumpet take.", Source: "Beabadoobee, Song Exploder", URL: "https://songexploder.net/wp-content/uploads/2024/09/Song-Exploder-Beabadoobee-Transcript.pdf"},
	},
	"d836830d-fb62-41b1-bc2a-fc899d1c99cc": {
		{Text: "James Mercer switched from a Shure SM57 to a RØDE NT1 to capture more detail in the guitar on the album version.", Source: "James Mercer, Song Exploder", URL: "https://songexploder.net/transcripts/the-shins-transcript.pdf"},
		{Text: "Mercer tucked a keyboard bass sound under the electric bass to fill notes he had trouble recreating from Dave Hernandez’s demo part.", Source: "James Mercer, Song Exploder", URL: "https://songexploder.net/transcripts/the-shins-transcript.pdf"},
	},
	"6d2a3c6b-bc24-46b2-bdac-2a39fae954a1": {
		{Text: "The Tacoma guitar shop threw in a Rhythm Master drum machine with Ben Gibbard’s Fender Mustang. Its beat became the starting point for this track.", Source: "Ben Gibbard, Song Exploder", URL: "https://songexploder.net/transcripts/death-cab-for-cutie-transcript.pdf"},
		{Text: "Jason McGerr added a double-time drum part against the machine beat, giving the album version more drive than the half-time demo.", Source: "Ben Gibbard, Song Exploder", URL: "https://songexploder.net/transcripts/death-cab-for-cutie-transcript.pdf"},
	},
	"576b93a0-74ab-4b53-bb19-aa3da3c783da": {
		{Text: "Adam Granduciel committed to the guitar and synth from his demo with Robbie Bennett, and kept his own demo bass in the finished track.", Source: "Adam Granduciel, Song Exploder", URL: "https://songexploder.net/transcripts/the-war-on-drugs-transcript.pdf"},
		{Text: "Lucius singers Jess Wolfe and Holly Laessig started by recording layers of sustained harmony, filling the role of a synth pad.", Source: "Adam Granduciel, Song Exploder", URL: "https://songexploder.net/transcripts/the-war-on-drugs-transcript.pdf"},
	},
	"7563cdc1-4fc1-4c94-a846-5029b81e9f37": {
		{Text: "The band needed a new song to close its sets, so Dan Wilson wrote one around the end of a night at a bar.", Source: "Dan Wilson, Song Exploder", URL: "https://songexploder.net/transcripts/semisonic-transcript.pdf"},
		{Text: "Wilson was expecting a child when he wrote it. Partway through, he realized the song could also be about being born.", Source: "Dan Wilson, Song Exploder", URL: "https://songexploder.net/transcripts/semisonic-transcript.pdf"},
	},
	"c7f49e89-1368-4e97-8a59-9829b59e7bb5": {
		{Text: "Paul Simon encouraged Nick Laird-Clowes to choose a title people could ask for in a record shop.", Source: "Nick Laird-Clowes, The Guardian", URL: "https://www.theguardian.com/culture/2024/apr/08/nick-drakes-dream-academy-life-in-a-northern-town-paul-simon"},
		{Text: "David Gilmour helped build the wind sound by combining several separate tracks in the studio.", Source: "Nick Laird-Clowes, Mix", URL: "https://www.mixonline.com/recording/classic-tracks/classic-tracks-life-northern-town-dream-academy-367595"},
		{Text: "Kate St John sang backing vocals with her flatmate June Lawrence. Benedict Hoffnung played timpani.", Source: "Kate St John, The Guardian", URL: "https://www.theguardian.com/culture/2024/apr/08/nick-drakes-dream-academy-life-in-a-northern-town-paul-simon"},
	},

	"66908b7f-050f-4e8d-82b0-a768a3d80c63": {
		{Text: "Lindsey Buckingham added the acoustic guitar late to answer the phrasing of the verse vocal.", Source: "Lindsey Buckingham, Song Exploder", URL: "https://songexploder.net/transcripts/fleetwood-mac-transcript.pdf"},
		{Text: "Christine McVie and Stevie Nicks joined Buckingham to work out a three-part backing harmony after he recorded the lead.", Source: "Lindsey Buckingham, Song Exploder", URL: "https://songexploder.net/transcripts/fleetwood-mac-transcript.pdf"},
		{Text: "John McVie supplied the melodic bass line in the chorus after Buckingham asked for a steadier part in the verses.", Source: "Lindsey Buckingham, Song Exploder", URL: "https://songexploder.net/transcripts/fleetwood-mac-transcript.pdf"},
	},
	"15e883d4-a77c-4bc8-aa2b-42209946b42e": {
		{Text: "Peggy Lee first heard Little Willie John’s recording because her bassist Max Bennett brought it to her.", Source: "Peggy Lee interview", URL: "https://www.peggylee.com/thirty-years-of-fever/"},
		{Text: "Peggy Lee built the recording around bass, drums, and finger snaps. Jack Marshall conducted the session.", Source: "Peggy Lee interview", URL: "https://www.peggylee.com/thirty-years-of-fever/"},
		{Text: "The 1958 recording came out as a single. Its first appearance on a long-playing album was the 1960 compilation All Aglow Again.", Source: "Peggy Lee official archive", URL: "https://www.peggylee.com/thirty-years-of-fever/"},
	},
	"d4e0a590-e461-499a-8f62-b595b6c65ada": {
		{Text: "Peter Buck recalled that the shape of Out of Time only became clear to him as R.E.M. mixed it at Prince’s Paisley Park studio.", Source: "Peter Buck interview, Salon", URL: "https://www.salon.com/2016/12/17/peter-buck-chimes-looking-back-at-r-e-ms-out-of-time-and-losing-our-religion/"},
	},
}

func curatedDJStories(track metadata.CanonicalTrack) []metadata.TrackNote {
	for _, id := range track.Identifiers {
		if id.Scheme == metadata.IdentifierMusicBrainz {
			if note, ok := djStories[id.Value]; ok {
				return append([]metadata.TrackNote{note}, additionalDJStories[id.Value]...)
			}
		}
	}
	return nil
}
