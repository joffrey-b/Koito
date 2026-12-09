<div align="center">
  
![Koito logo](https://github.com/user-attachments/assets/bd69a050-b40f-4da7-8ff1-4607554bfd6d)

_Koito (小糸) is a Japanese surname. It is also homophonous with the words 恋と (koi to), meaning "and/with love"._

</div>

<div align="center">
  
  [![Ko-Fi](https://img.shields.io/badge/Ko--fi-F16061?style=for-the-badge&logo=ko-fi&logoColor=white)](https://ko-fi.com/gabehf)
  
</div>

> [!NOTE]
> **This is a personal fork of [Koito](https://github.com/gabehf/Koito) by Gabe Farrell.** All credit for Koito goes to its author: please star and support the original project.
> This fork adds a few opt-in options and publishes an up-to-date Docker image. With none of the options below set, it behaves like upstream Koito.

## What this fork adds

| Variable | Effect |
| --- | --- |
| `KOITO_DATE_FORMAT` | Date format using `DD`, `MM` and `YYYY`, e.g. `DD/MM/YYYY`. Default: browser locale. |
| `KOITO_CLOCK_FORMAT` | `12h` or `24h`. Default: browser locale. |
| `KOITO_WEEK_START` | First day of the week in activity grids, e.g. `Monday`. Default: browser locale. |
| `KOITO_CALENDAR_PERIODS` | `true` makes the day, week, month and year stats follow the calendar (the year starts on January 1st) instead of rolling windows (the last 365 days). |

The "interest over time" graph also gets axes and a tooltip, and follows the date format above.

Full details are in the [configuration reference](docs/src/content/docs/reference/configuration.md) of this repository.

### Fork features

None of them changes the database. Issue numbers refer to the upstream repository.

- **Better cover art** ([#306](https://github.com/gabehf/Koito/issues/306)): the Deezer search by artist and album, which never returned results, is fixed. An album not found under its exact title is searched again without edition labels such as "(EP)", "- Single", "(Deluxe Edition)" or "(Remastered 2011)", and Deezer's blank placeholder pictures are no longer saved as artist images.
- **Search images again** ([#333](https://github.com/gabehf/Koito/issues/333)): a "Search again" button in the image dialog of albums and artists.
- **Missing images** ([#344](https://github.com/gabehf/Koito/issues/344)): a settings tab listing the albums and artists without an image, most played first, with a button to search for each one or all of them.
- **Top songs playlist**: a **Playlist** button on the Rewind page makes a playlist of the period's top songs, as many as you choose (up to 500), on the Subsonic server Koito fetches images from (`KOITO_SUBSONIC_URL` and `KOITO_SUBSONIC_PARAMS`), such as Navidrome. A preview first shows the songs found in the library and how each was matched (artist and title without capitals, accents or featured-artist credits, then the same album or edition); songs the library doesn't have are skipped and the next ones take their places. Making it again replaces the playlist's songs. As it writes to the server, it needs a login. Until playlists can be made, the button's window says what's missing: those two settings, a login, or both.
- **Duplicates**: a settings tab listing the artists, albums and songs that are most likely the same under slightly different names (the same once capitals, accents, spaces and punctuation are set aside; songs with or without a featured-artist credit, when the featured artists agree), each group with a suggested entry to keep and a button to merge the others into the one you pick, and the listens of the same song logged again within 10 seconds, with a button to delete them. Groups that aren't duplicates can be marked as such; this browser remembers it.
- **A day's listens** ([#304](https://github.com/gabehf/Koito/issues/304)): click a day in an activity grid to see what you listened to that day.
- **Listening habits** ([#16](https://github.com/gabehf/Koito/issues/16)): a home page card showing when you listen, by hour of the day and day of the week, in minutes or plays, for the period picked on the home page.
- **Rewind highlights**: each monthly or yearly Rewind shows your favourite day and hour, your biggest day (linked to that day's listens), your best discovery (the most played artist first heard in that period) and a comparison with the month or year before, when your history covers it. Yearly Rewinds add a month-by-month chart with your top month and each month's top artist. A **Play** button presents a Rewind as a story, one full-screen slide at a time, and a **Share** button turns it into an image the size of a phone story, in your theme, to download or share. Its numbers get thousands separators and the minutes/hours/days switch, and its per-day averages count the right number of days. From December 1st, the current year's Rewind is there too, marked "so far", to share it at the same time as other year reviews: it covers January 1st to today and is compared with the same dates of the year before; in January, it becomes the full year's Rewind.
- **More Rewind facts**: each Rewind also shows the song you played the most times in a row (no other song in between, no pause over 30 minutes) and in one day; your longest run of days with music, and with one artist; the artist that climbed the most places into your top 10 since the month or year before, and the one you left behind (5 places or more, ranked like the top lists); your top 5 artists beside those of the month or year before, with each one's place in the other; the artist you came back to after a year or more without it; your listening style, from the share of your plays that went to your top 5 artists; the first and last songs of the period; the round number of plays you reached (100, 500, 1,000, 2,500, 5,000, then every 10,000); and each top artist's favourite song. Yearly Rewinds add the artists in your top 10 for at least 3 years in a row. All of them appear on the Rewind page and in its story, only when there is something to show.
- **Time units** ([#269](https://github.com/gabehf/Koito/issues/269)): click the time listened, in the all-time stats or on an artist, album or track page, to switch between minutes, hours and days.
- **Undated listens** ([#393](https://github.com/gabehf/Koito/issues/393)): listens imported without a date, stored as January 1st, 1970, still count in totals but no longer distort the days active, the average daily plays, the listening habits or the first-listen dates (no more "Listening since 01/01/1970").
- **Deezer import**: drop Deezer's data export into the `import` folder (see the included pull requests below).
- **Fewer duplicates**: a listen whose names differ from what Koito has only by capitals ("Rise to Fall" for "Rise To Fall"), by MusicBrainz's spelling of an artist, or by how a featured artist is credited ("Kundalini (Ft. The Pretty Wild)" for "Kundalini" by Deadlands and The Pretty Wild) goes to the existing artist, album or track instead of creating a new one. A merge keeps the merged entry's names and MusicBrainz ID, so listens under the old name keep going to it. Different featured artists, other editions of an album and other MusicBrainz recordings stay apart, and the Koito import still rebuilds an export exactly.
- **Fixes**: the all-time stats no longer fail on a fresh install ([#301](https://github.com/gabehf/Koito/issues/301)), days active are counted in your timezone rather than in UTC, and a failed Cover Art Archive request no longer crashes Koito.

### Included pull requests not yet merged upstream

Thanks to their authors. None of them changes the database.

- [#373](https://github.com/gabehf/Koito/pull/373) by @patrikrog: fixes ListenBrainz history imports failing on decimal timestamps.
- [#323](https://github.com/gabehf/Koito/pull/323) by @gbPagano: splits Spotify multi-artist credits in ListenBrainz imports and submissions.
- [#370](https://github.com/gabehf/Koito/pull/370) by @olioby: `KOITO_BACKFILL_MEDIA_ON_STARTUP=false` skips fetching missing artist and album images and track durations at every startup. Default: `true`.
- [#342](https://github.com/gabehf/Koito/pull/342) by @noisesfromspace: thousands separators in the all-time stats, following the browser locale.
- [#395](https://github.com/gabehf/Koito/pull/395) by @Squiddim: Dracula and Nord themes.
- [#380](https://github.com/gabehf/Koito/pull/380) by @otomir23: `started_at` in the now-playing API, for progress bars.
- [#349](https://github.com/gabehf/Koito/pull/349) by @FibreTTP: Subsonic ping compatible with LMS.
- [#334](https://github.com/gabehf/Koito/pull/334) and [#336](https://github.com/gabehf/Koito/pull/336) by @jgonet: faster SQLite writes and fewer duplicate image lookups.
- [#376](https://github.com/gabehf/Koito/pull/376) by @antedebaas: import of Deezer's data export (`.xlsx`). Adapted in this fork: plays under 30 seconds are skipped, track lengths are asked from Deezer by ISRC instead of taking the time played as the track's length, a workbook with only the listening history also works, and the export's personal data sheets are not read. See the [import guide](docs/src/content/docs/guides/importing.md#deezer).

### Docker image

`ghcr.io/joffrey-b/koito:latest` is built from this repository for amd64 and arm64, on Alpine Linux, and rebuilt every week to pick up security updates. Each build is started and health-checked on both architectures before it is published.

Coming from `gabehf/koito`? Change the `image:` line and keep your volume. This fork doesn't change the database schema, so you can switch back the same way.


Koito is a modern, themeable ListenBrainz-compatible scrobbler for self-hosters who want control over their data and insights into their listening habits.
It supports relaying to other compatible scrobblers, so you can try it safely without replacing your current setup.

> This project is under active development and still considered "unstable", which means the main branch can be unusable at times, and some breaking changes may occur. If you don't want to replace your current scrobbler
> with Koito quite yet, you can [set up a relay](https://koito.io/guides/scrobbler/#set-up-a-relay) from Koito to another ListenBrainz-compatible
> scrobbler. This is what I've been doing for the entire development of this app and it hasn't failed me once. Or, you can always use something
> like [multi-scrobbler](https://github.com/FoxxMD/multi-scrobbler).

## Features

- ⚡ More performant than similar software
- 🖌️ Sleek UI
- 🔁 Compatible with anything that scrobbles to ListenBrainz
- 🔌 Easy relay to your existing setup
- 📂 Import support for Maloja, ListenBrainz, LastFM, and Spotify

## Demo

You can view my public instance with my listening data at https://koito.mnrva.dev

## Screenshots

![screenshot one](assets/screenshot1_2.png)
![screenshot two](assets/screenshot2.png)
![screenshot three](assets/screenshot3.png)

## Installation

See the [installation guide](https://koito.io/guides/installation/), or, if you just want to cut to the chase, use this docker compose file with a minimal configuration:

```yaml
services:
  koito:
    image: ghcr.io/joffrey-b/koito:latest
    container_name: koito
    ports:
      - "4110:4110"
    volumes:
      - ./koito:/etc/koito
    environment:
      # Optional, see "What this fork adds" above
      - KOITO_DATE_FORMAT=DD/MM/YYYY
      - KOITO_CLOCK_FORMAT=24h
      - KOITO_WEEK_START=Monday
      - KOITO_CALENDAR_PERIODS=true
    # Optional: lets Docker report whether Koito is up (upstream issue #364).
    # Adjust the port if you changed KOITO_LISTEN_PORT.
    healthcheck:
      test: ["CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:4110/apis/web/v1/health"]
      interval: 30s
      timeout: 5s
      retries: 3
    restart: unless-stopped
```

## Importing Data

See the [data importing guide](https://koito.io/guides/importing/) in the docs.

Before importing, it is recommended you set up any image sources you want to have enabled. You can view the configuration options for image sources in the full list of configuration options.

## Full list of configuration options

See the [configuration reference](https://koito.io/reference/configuration/) in the docs.

## Contributing

There are currently some known issues that I am actively working on, in addition to adding new features. If you want to contribute (especially more and more robust testing) feel free to fork the repository and make a pull request with your changes.

If you have any feature ideas, open a GitHub issue to let me know. I'm sorting through ideas to decide which data visualizations and customization options to add next.

You can also donate money to me, @gabehf, the primary developer, via the "sponsor" or "ko-fi" buttons, and I will spend that money on luxurious trips and fine cuisine in foreign countries, or rent.

## Albums that fueled development + notes

More relevant here than any of my other projects...

Not just during development, you can see my complete listening data on my [live demo instance](https://koito.mnrva.dev).

#### Random notes

- I find it a little annoying when READMEs use emoji but everyone else is doing it so I felt like I had to...
- About 50% of the reason I built this was minor/not-so-minor greivances with Maloja. Could I have just contributed to Maloja? Maybe, but I like building stuff and I like Koito's UI a lot more anyways.
