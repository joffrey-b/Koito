---
title: Importing Data
description: How to import your existing listening history from other services into Koito.
---

Koito currently supports the following sources to import data from:

- Spotify
- Maloja
- LastFM (using https://lastfm.ghan.nl/export/)
- ListenBrainz
- Deezer

:::note
ListenBrainz and LastFM imports can take a long time for large imports due to MusicBrainz requests being throttled at one per second. If you want these imports to go faster, you can [disable MusicBrainz](/reference/configuration/#koito_disable_musicbrainz) in the config while running the importer.
However, this means that artist aliases will not be automatically fetched for imported artists.
You can also use [your own MusicBrainz mirror](https://musicbrainz.org/doc/MusicBrainz_Server/Setup) and [disable MusicBrainz rate limiting](/reference/configuration/#koito_musicbrainz_url) in the config if you want imports to be faster.
:::

## Spotify

To get your data from Spotify, you first need to request your extended streaming history from [the Spotify privacy page](https://www.spotify.com/us/account/privacy/).
The export could take up to 30 days, according to Spotify. Then, all you have to do is put the `.json` files from your data export into the `import` folder in your config directory, and restart Koito. The data import will then start automatically.

Koito relies on file names to find files to import. If the files aren't being imported automatically, make sure they contain `Streaming_History_Audio` in the file name.

![The Spotify data export page](../../../assets/spotify_export.png)

## Maloja

You can download your data from Maloja by clicking the `Export` button under Download Data on the `/admin_overview` page of your Maloja instance.
Then, put the resuling `.json` file into the `import` folder in your config directory, and restart Koito. The data import will then start automatically.

Koito relies on file names to find files to import. If the files aren't being imported automatically, make sure they contain `maloja` in the file name.

:::note
Maloja may have missing or inconsistent track duration information, which means that the 'Hours Listened' statistic may be incorrect after a Maloja import. However, track durations will be filled in as you submit listens using the API.
:::

## LastFM

First, create an export file using [this tool from ghan.nl](https://lastfm.ghan.nl/export/) in JSON format. Then, place the resulting file into the `import` folder in your config directory.
Once you restart Koito, it will automatically detect the file as a Last FM import, and begin adding your listen activity immediately.

Koito relies on file names to find files to import. If the files aren't being imported automatically, make sure they contain `recenttracks` in the file name.

:::note
LastFM exports do not include track duration information, which means that the 'Hours Listened' statistic may be incorrect after importing.
However, track durations will be filled in as you submit listens using the API.
:::

## ListenBrainz

Create a ListenBrainz export file using [the export tool on the ListenBrainz website](https://listenbrainz.org/settings/export/). Then, place the resulting `.zip` file into the `import`
folder in your config directory. Once you restart Koito, your ListenBrainz activity will immediately start being imported.

Koito relies on file names to find files to import. If the files aren't being imported automatically, make sure they contain `listenbrainz` in the file name.

## Deezer

Request a copy of your personal data from Deezer, in the privacy section of your account settings. Deezer sends an `.xlsx`
file; place it into the `import` folder in your config directory and restart Koito.

Only the `10_listeningHistory` sheet is read; the other sheets of the export, with your personal details, are ignored. A workbook
containing only the listening history also works, as long as its first sheet keeps the `Song Title`, `Artist` and `Date` columns
(and `Album Title`, `Listening Time` and `ISRC` if you have them).

Deezer lists every track you started, including the ones skipped after a few seconds, so plays shorter than 30 seconds are left out,
like Last.fm and ListenBrainz do. Deezer's dates are in UTC and mark when each play ended, as in Spotify's export;
Koito keeps them as they are.

The export doesn't include track lengths, which Koito needs to count your time listened. During the import, Koito asks Deezer for
the length of each track by its ISRC (the track's code in the export). This takes about 3 minutes per 1,000 different tracks, before
the listens start being saved. When Deezer
can't be asked (it is disabled with `KOITO_DISABLE_DEEZER`, it can't be reached, or the export has no `ISRC` column), or doesn't
know the track, Koito estimates the length from the `Listening Time` of your plays: the time most of them lasted, which is when the
track ends.

Koito relies on file names to find files to import. If the file isn't being imported automatically, make sure its name contains
`deezer` and ends in `.xlsx`.
