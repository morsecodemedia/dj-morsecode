import MusicKit
import SwiftUI

@main
struct MusicKitProbe: App {
    var body: some Scene {
        WindowGroup("MusicKit Playback Probe") {
            ProbeView()
                .frame(minWidth: 480, minHeight: 350)
        }
    }
}

private struct PlaybackSample {
    let songID: MusicItemID
    let position: TimeInterval
}

private struct ProbeView: View {
    @State private var query = ""
    @State private var songs: [Song] = []
    @State private var canPlay = false
    @State private var busy = false
    @State private var status = "Authorize Apple Music to begin."
    @State private var confirmation = ""
    @State private var playing = false
    @State private var sample: PlaybackSample?

    private var player: ApplicationMusicPlayer { .shared }

    var body: some View {
        VStack(alignment: .leading) {
            HStack {
                Button("Authorize") { run(authorize) }
                TextField("Find songs", text: $query)
                    .onSubmit(search)
                Button("Search", action: search)
                    .disabled(!canPlay || query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            List(songs) { song in
                HStack {
                    VStack(alignment: .leading) {
                        Text(song.title)
                        Text(song.artistName).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Button("Play") {
                        run {
                            sample = nil
                            confirmation = ""
                            player.queue = ApplicationMusicPlayer.Queue(for: songs, startingAt: song)
                            try await ApplicationMusicPlayer.shared.play()
                            status = "Requested \(song.title)."
                        }
                    }
                    .disabled(!canPlay)
                }
            }
            HStack {
                Button(playing ? "Pause" : "Resume") {
                    run {
                        if playing {
                            player.pause()
                        } else {
                            try await ApplicationMusicPlayer.shared.play()
                        }
                    }
                }
                Button("Skip") {
                    run {
                        sample = nil
                        confirmation = ""
                        try await ApplicationMusicPlayer.shared.skipToNextEntry()
                    }
                }
            }
            .disabled(!canPlay || player.queue.currentEntry == nil)
            Text(status)
            if !confirmation.isEmpty {
                Text(confirmation).monospacedDigit()
            }
        }
        .padding()
        .disabled(busy)
        .task {
            while !Task.isCancelled {
                observePlayback()
                do {
                    try await Task.sleep(for: .milliseconds(500))
                } catch {
                    break
                }
            }
        }
    }

    private func run(_ action: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        Task { @MainActor in
            defer { busy = false }
            do {
                try await action()
            } catch {
                status = error.localizedDescription
            }
        }
    }

    private func authorize() async throws {
        canPlay = false
        let authorization = await MusicAuthorization.request()
        guard authorization == .authorized else {
            status = "Apple Music authorization is \(authorization)."
            return
        }
        let subscription = try await MusicSubscription.current
        canPlay = subscription.canPlayCatalogContent
        status = canPlay ? "Apple Music catalog playback is available." : "Catalog playback requires an eligible Apple Music subscription."
    }

    private func search() {
        let term = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard canPlay, !term.isEmpty else { return }
        run {
            var request = MusicCatalogSearchRequest(term: term, types: [Song.self])
            request.limit = 8
            songs = Array(try await request.response().songs)
            status = songs.isEmpty ? "No songs found." : "Choose a song to play."
        }
    }

    private func observePlayback() {
        playing = player.state.playbackStatus == .playing
        let position = player.playbackTime
        guard playing, position.isFinite, case .song(let song)? = player.queue.currentEntry?.item else {
            confirmation = ""
            sample = nil
            return
        }
        if let sample, sample.songID == song.id, position > sample.position {
            confirmation = "Playing \(song.title) [\(song.id.rawValue)] · \(position.formatted(.number.precision(.fractionLength(1)))) s"
        } else {
            confirmation = ""
        }
        sample = PlaybackSample(songID: song.id, position: position)
    }
}
