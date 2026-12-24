# MusicKit playback probe

The macOS probe in [MusicKitProbe.swift](../tools/musickit-probe/MusicKitProbe.swift) checks catalog authorization, subscription eligibility, and playback using `ApplicationMusicPlayer`. The probe runs independently of the terminal app. DJ MorseCode currently uses Apple Music storefront search with browser handoff. See the [user manual](USER-MANUAL.md#configure-sources) for catalog configuration.

Type-check the source with Xcode installed:

```bash
xcrun swiftc -swift-version 6 -parse-as-library -typecheck tools/musickit-probe/MusicKitProbe.swift
```

For live verification:

1. Create a macOS SwiftUI App target in Xcode and replace its generated Swift sources with `MusicKitProbe.swift`.
2. Set the target's signing team and bundle identifier to a registered App ID with MusicKit enabled under **App Services**. Set **Privacy – Media Library Usage Description** (`NSAppleMusicUsageDescription`) to explain that the app probes Apple Music catalog playback. Enable outgoing network connections if the target uses App Sandbox. [Enable MusicKit for an App ID](https://developer.apple.com/help/account/services/musickit/), [MusicKit framework](https://developer.apple.com/documentation/musickit)
3. Run the app with an Apple Account that can play the Apple Music catalog. Click **Authorize**, search for a song, and click **Play**. Check that the app reports the expected song ID with an advancing playback position. Pause and resume, then skip to the next song and check that its ID and position update.

The probe type-checks against the macOS SDK. Verification of authorization and actual playback still requires the configured app and subscriber account. An eventual DJ MorseCode integration should record a listen only after the current MusicKit song matches the requested item and its playback position advances.
