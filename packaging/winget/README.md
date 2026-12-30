# winget

Manifests for submitting unbotch to [winget-pkgs](https://github.com/microsoft/winget-pkgs).
`manifests/p/pritam-ago/unbotch/<version>/` mirrors the path the files take in that repo.

For a new release, copy the version folder, change `PackageVersion`, the two
`InstallerUrl`s, `RelativeFilePath`s, `ReleaseDate` and `ReleaseNotesUrl`, and set each
`InstallerSha256` to the zip's SHA-256 (upper case), from the release's checksums file.

To test on Windows: `winget validate <folder>`, then, after
`winget settings --enable LocalManifestFiles` in an admin terminal,
`winget install --manifest <folder>`.
