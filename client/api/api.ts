interface getItemsArgs {
  limit: number;
  period: string;
  page: number;
  artist_id?: number;
  album_id?: number;
  track_id?: number;
}
interface getActivityArgs {
  step: string;
  range: number;
  month: number;
  year: number;
  artist_id: number;
  album_id: number;
  track_id: number;
}
interface timeframe {
  week?: number;
  month?: number;
  year?: number;
  from?: number;
  to?: number;
  period?: string;
}
interface getInterestArgs {
  buckets: number;
  artist_id: number;
  album_id: number;
  track_id: number;
}

async function handleJson<T>(r: Response): Promise<T> {
  if (!r.ok) {
    const err = await r.json();
    throw Error(err.error);
  }
  return (await r.json()) as T;
}

export async function apiFetch<T>(
  path: string,
  params?: Record<string, string | number | undefined>,
): Promise<T> {
  let url = path;
  if (params) {
    const searchParams = new URLSearchParams();
    for (const [key, val] of Object.entries(params)) {
      if (val !== undefined) searchParams.set(key, String(val));
    }
    const qs = searchParams.toString();
    if (qs) url += "?" + qs;
  }
  const r = await fetch(url);
  return handleJson<T>(r);
}

async function getTopAlbums(
  args: getItemsArgs,
): Promise<PaginatedResponse<Ranked<Album>>> {
  let url = `/apis/web/v1/top/albums?period=${args.period}&limit=${args.limit}&page=${args.page}`;
  if (args.artist_id) url += `&artist_id=${args.artist_id}`;

  const r = await fetch(url);
  return handleJson<PaginatedResponse<Ranked<Album>>>(r);
}

function search(q: string): Promise<SearchResponse> {
  q = encodeURIComponent(q);
  return fetch(`/apis/web/v1/search?q=${q}`).then(
    (r) => r.json() as Promise<SearchResponse>,
  );
}

function imageUrl(id: string, size: string) {
  if (!id) {
    id = "default";
  }
  return `/image/${size}/${id}`;
}
function replaceImage(
  type: string,
  id: string,
  form: FormData,
): Promise<Response> {
  return fetch(`/apis/web/v1/${type}/${id}/image`, {
    method: "PATCH",
    body: form,
  });
}

// Searches the enabled image sources again and, if an image is found, replaces the current one.
// Responds 404 when no source has an image for the item.
function refetchImage(
  type: "album" | "artist",
  id: number,
): Promise<Response> {
  return fetch(`/apis/web/v1/${type}/${id}/image/refetch`, {
    method: "POST",
  });
}

async function getMissingImages(
  type: "album" | "artist",
  limit = 50,
): Promise<MissingImagesResponse> {
  const r = await fetch(
    `/apis/web/v1/images/missing?type=${type}&limit=${limit}`,
  );
  return handleJson<MissingImagesResponse>(r);
}

// A playlist of a year's or a month's top tracks, on the Subsonic server.
type TopPlaylistParams = {
  year: number;
  month?: number; // the whole year without it
  songs: number;
  name?: string; // "Your Top Songs <period>" when empty
  expect?: string[]; // the previewed songs: the playlist is made only if they are still those
};

async function previewTopPlaylist(p: TopPlaylistParams): Promise<PlaylistPlan> {
  const q = new URLSearchParams({ year: String(p.year), songs: String(p.songs) });
  if (p.month) q.set("month", String(p.month));
  if (p.name) q.set("name", p.name);
  const r = await fetch(`/apis/web/v1/playlists/top?${q}`);
  return handleJson<PlaylistPlan>(r);
}

async function createTopPlaylist(p: TopPlaylistParams): Promise<PlaylistResult> {
  const r = await fetch("/apis/web/v1/playlists/top", {
    method: "POST",
    body: JSON.stringify(p),
  });
  return handleJson<PlaylistResult>(r);
}

async function getDuplicates(): Promise<DuplicatesResponse> {
  const r = await fetch("/apis/web/v1/duplicates");
  return handleJson<DuplicatesResponse>(r);
}

// Deletes the listen of a track at a Unix time.
function deleteListenAt(trackId: number, unix: number): Promise<Response> {
  return fetch(`/apis/web/v1/listens?track_id=${trackId}&unix=${unix}`, {
    method: "DELETE",
  });
}

function mergeTracks(from: number, to: number): Promise<Response> {
  return fetch(`/apis/web/v1/track/${to}/merge`, {
    method: "POST",
    body: JSON.stringify({ merge_from_id: from }),
  });
}
function mergeAlbums(
  from: number,
  to: number,
  replaceImage: boolean,
): Promise<Response> {
  return fetch(`/apis/web/v1/album/${to}/merge`, {
    method: "POST",
    body: JSON.stringify({ merge_from_id: from, replace_image: replaceImage }),
  });
}
function mergeArtists(
  from: number,
  to: number,
  replaceImage: boolean,
): Promise<Response> {
  return fetch(`/apis/web/v1/artist/${to}/merge`, {
    method: "POST",
    body: JSON.stringify({ merge_from_id: from, replace_image: replaceImage }),
  });
}
function login(
  username: string,
  password: string,
  remember: boolean,
): Promise<Response> {
  return fetch(`/apis/web/v1/login`, {
    method: "POST",
    body: JSON.stringify({
      username: username,
      password: password,
      remember_me: remember,
    }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}
function logout(): Promise<Response> {
  return fetch(`/apis/web/v1/logout`, {
    method: "POST",
  });
}

function getCfg(): Promise<Config> {
  return fetch(`/apis/web/v1/config`).then((r) => r.json() as Promise<Config>);
}

function submitListen(id: string, ts: Date): Promise<Response> {
  const ms = new Date(ts).getTime();
  const unix = Math.floor(ms / 1000);
  return fetch(`/apis/web/v1/listens`, {
    method: "POST",
    body: JSON.stringify({
      track_id: Number(id),
      unix: unix,
      client: "Koito Web UI",
    }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}

function getApiKeys(): Promise<ApiKey[]> {
  return fetch(`/apis/web/v1/user/apikeys`).then(
    (r) => r.json() as Promise<ApiKey[]>,
  );
}
const createApiKey = async (label: string): Promise<ApiKey> => {
  const r = await fetch(`/apis/web/v1/user/apikeys`, {
    method: "POST",
    body: JSON.stringify({ label: label }),
    headers: {
      "Content-Type": "application/json",
    },
  });
  if (!r.ok) {
    let errorMessage = `error: ${r.status}`;
    try {
      const errorData: ApiError = await r.json();
      if (errorData && typeof errorData.error === "string") {
        errorMessage = errorData.error;
      }
    } catch (e) {
      console.error("unexpected api error:", e);
    }
    throw new Error(errorMessage);
  }
  const data: ApiKey = await r.json();
  return data;
};
function deleteApiKey(id: number): Promise<Response> {
  return fetch(`/apis/web/v1/user/apikeys/${id}`, {
    method: "DELETE",
  });
}
function updateApiKeyLabel(id: number, label: string): Promise<Response> {
  return fetch(`/apis/web/v1/user/apikeys/${id}`, {
    method: "PATCH",
    body: JSON.stringify({ label: label }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}

function deleteItem(itemType: string, id: number): Promise<Response> {
  return fetch(`/apis/web/v1/${itemType}/${id}`, {
    method: "DELETE",
  });
}
function updateUser(username: string, password: string) {
  const form = new URLSearchParams();
  form.append("username", username);
  form.append("password", password);
  return fetch(`/apis/web/v1/user`, {
    method: "PATCH",
    body: JSON.stringify({ username: username, password: password }),
    headers: {
      "Content-Type": "application/json",
    },
  });
}
function getAliases(type: string, id: number): Promise<Alias[]> {
  return fetch(`/apis/web/v1/${type}/${id}/aliases`).then(
    (r) => r.json() as Promise<Alias[]>,
  );
}
function createAlias(
  type: string,
  id: number,
  alias: string,
): Promise<Response> {
  return fetch(`/apis/web/v1/${type}/${id}/aliases`, {
    method: "POST",
    body: JSON.stringify({ alias: alias }),
  });
}
function deleteAlias(
  type: string,
  id: number,
  alias: string,
): Promise<Response> {
  return fetch(`/apis/web/v1/${type}/${id}/aliases`, {
    method: "DELETE",
    body: JSON.stringify({ alias: alias }),
  });
}
function setPrimaryAlias(
  type: string,
  id: number,
  alias: string,
): Promise<Response> {
  return fetch(`/apis/web/v1/${type}/${id}/aliases/primary`, {
    method: "PATCH",
    body: JSON.stringify({ alias: alias }),
  });
}
function updateMbzId(
  type: string,
  id: number,
  mbzid: string,
): Promise<Response> {
  return fetch(`/apis/web/v1/${type}/${id}`, {
    method: "PATCH",
    body: JSON.stringify({ mbid: mbzid }),
  });
}
function getAlbum(id: number): Promise<Album> {
  return fetch(`/apis/web/v1/album/${id}`).then(
    (r) => r.json() as Promise<Album>,
  );
}

function deleteListen(listen: Listen): Promise<Response> {
  const ms = new Date(listen.time).getTime();
  const unix = Math.floor(ms / 1000);
  return fetch(
    `/apis/web/v1/listens?track_id=${listen.track.id}&unix=${unix}`,
    {
      method: "DELETE",
    },
  );
}
function getExport() {}

async function getRewindStats(args: timeframe): Promise<RewindStats> {
  const r = await fetch(
    `/apis/web/v1/summary?week=${args.week}&month=${args.month}&year=${args.year}&from=${args.from}&to=${args.to}`,
  );
  return handleJson<RewindStats>(r);
}

export {
  getTopAlbums,
  search,
  replaceImage,
  mergeTracks,
  mergeAlbums,
  mergeArtists,
  imageUrl,
  login,
  logout,
  getCfg,
  deleteItem,
  updateUser,
  getAliases,
  createAlias,
  deleteAlias,
  setPrimaryAlias,
  updateMbzId,
  getApiKeys,
  createApiKey,
  deleteApiKey,
  updateApiKeyLabel,
  deleteListen,
  getAlbum,
  getExport,
  submitListen,
  getRewindStats,
  refetchImage,
  getMissingImages,
  getDuplicates,
  deleteListenAt,
  previewTopPlaylist,
  createTopPlaylist,
};
type MissingImageItem = {
  id: number;
  name: string;
  artists?: string[];
  listen_count: number;
};
type MissingImagesResponse = {
  type: "album" | "artist";
  total: number;
  items: MissingImageItem[];
};
// One of the top tracks, with the Subsonic library's song chosen for it.
type PlaylistEntry = {
  rank: number;
  track_id: number;
  title: string;
  artists: string[];
  album: string;
  listens: number;
  song?: { id: string; title: string; album: string; artists: string[] };
  // How the song was chosen: on the same album, on the same album once its edition is set aside,
  // the only version, or the version played the most on the server.
  rule?: "same_album" | "edition_aside" | "only_version" | "most_played";
  skipped?: "not_found" | "same_song";
};
type PlaylistPlan = {
  name: string;
  asked: number;
  songs: PlaylistEntry[]; // in the playlist, in order
  skipped: PlaylistEntry[]; // left out, their places filled by the next tracks
  replaces: boolean; // the user's playlist with that name gets these songs instead
};
type PlaylistResult = PlaylistPlan & { playlist_id: string };
// An entry of a group of possible duplicates; each group starts with the one suggested to keep.
type Duplicate = {
  id: number;
  name: string;
  artists?: string[]; // an album's main artist; a track's artists
  album?: string; // a track's album
  album_id?: number;
  listens: number;
};
// A listen of the same track as the one just before it, a few seconds later.
type QuickRepeat = {
  track_id: number;
  title: string;
  artists: string[] | null;
  listened_at: number; // Unix time
  gap: number; // seconds after the listen before it
};
type DuplicatesResponse = {
  artists: Duplicate[][];
  albums: Duplicate[][];
  tracks: Duplicate[][];
  repeats: QuickRepeat[]; // the first 200, oldest first
  repeats_total: number;
};
type HabitBucket = {
  listens: number;
  seconds: number; // 0 when the tracks' durations are unknown
};
type ListeningHabits = {
  by_hour: HabitBucket[]; // 24 entries, index 0 = 00:00 to 00:59 local time
  by_weekday: HabitBucket[]; // 7 entries, index 0 = Sunday
};
type ImageList = {
  xs: string;
  small: string;
  medium: string;
  large: string;
  xl: string;
};
type Track = {
  id: number;
  title: string;
  artists: SimpleArtists[];
  listen_count: number;
  image: ImageList;
  album_id: number;
  musicbrainz_id: string;
  time_listened: number;
  first_listen: number;
  all_time_rank: number;
};
type SimpleTrack = {
  id: number;
  title: string;
  artists: SimpleArtists[];
  image: ImageList;
};
type Artist = {
  id: number;
  name: string;
  image: ImageList;
  aliases: string[];
  listen_count: number;
  musicbrainz_id: string;
  time_listened: number;
  first_listen: number;
  is_primary: boolean;
  all_time_rank: number;
};
type Album = {
  id: number;
  title: string;
  image: ImageList;
  listen_count: number;
  is_various_artists: boolean;
  artists: SimpleArtists[];
  musicbrainz_id: string;
  time_listened: number;
  first_listen: number;
  all_time_rank: number;
};
type Alias = {
  id: number;
  alias: string;
  source: string;
  is_primary: boolean;
};
type Listen = {
  time: string;
  track: SimpleTrack;
};
type PaginatedResponse<T> = {
  items: T[];
  total_record_count: number;
  has_next_page: boolean;
  current_page: number;
  items_per_page: number;
};
type Ranked<T> = {
  item: T;
  rank: number;
};
type ListenActivityItem = {
  start_time: string; // RFC 3339, the start of the day in the server's timezone
  listens: number;
};
type ListenActivityResponse = {
  activity: ListenActivityItem[];
  streak: number;
};
type InterestBucket = {
  bucket_start: Date;
  bucket_end: Date;
  listen_count: number;
};
type SimpleArtists = {
  name: string;
  id: number;
};
type Stats = {
  listen_count: number;
  track_count: number;
  album_count: number;
  artist_count: number;
  minutes_listened: number;
  days_active: number;
  avg_daily_plays: number;
  tracks_per_artist: number;
  albums_per_artist: number;
  longest_streak: number;
};
type SearchResponse = {
  albums: Album[];
  artists: Artist[];
  tracks: Track[];
};
type User = {
  id: number;
  username: string;
  role: "user" | "admin";
};
type ApiKey = {
  id: number;
  key: string;
  label: string;
  created_at: Date;
};
type ApiError = {
  error: string;
};
type Config = {
  default_theme: string;
  date_format: string;
  clock_format: string;
  week_start: string;
  playlists_enabled?: boolean; // playlists can be made on a Subsonic server
};
type NowPlaying = {
  currently_playing: boolean;
  started_at: number;
  track: Track;
};
type RewindStats = {
  title: string;
  top_artists: Ranked<Artist>[];
  top_albums: Ranked<Album>[];
  top_tracks: Ranked<Track>[];
  minutes_listened: number;
  avg_minutes_listened_per_day: number;
  plays: number;
  avg_plays_per_day: number;
  unique_tracks: number;
  unique_albums: number;
  unique_artists: number;
  new_tracks: number;
  new_albums: number;
  new_artists: number;
  // Highlights; absent when there is nothing to show.
  habits?: ListeningHabits;
  biggest_day?: { date: string; listens: number; seconds: number }; // date: YYYY-MM-DD
  best_discovery?: Artist; // listen_count and time_listened are for the period
  previous?: { minutes_listened: number; plays: number }; // the month or year before
  // Yearly Rewinds only: January to December. top_artist.listen_count is for the month.
  months?: {
    month: number;
    listens: number;
    seconds: number;
    top_artist?: Artist;
  }[];
  // For a period not over (YYYY-MM-DD): the last day covered so far and, for a year compared
  // with the same dates of the year before, the last of those dates.
  until?: string;
  previous_until?: string;
  // More facts; absent when there is nothing to show. Dates are YYYY-MM-DD, times Unix seconds.
  // An artist's listen_count and time_listened are for the period; tracks come without counts.
  on_repeat?: TrackPlays; // the most plays of a track in a row
  track_day?: TrackPlays; // the most plays of a track in one day
  streak?: Streak; // the longest run of days with music
  artist_streak?: Streak & { artist: Artist }; // the longest run of days with one artist
  biggest_climb?: RankChange; // since the month or year before
  biggest_drop?: RankChange; // since the month or year before; rank 0 when not played
  top_artists_shift?: {
    now: ArtistPlace[]; // the period's top artists; listen_count is for the period
    before: ArtistPlace[]; // the previous period's; listen_count is for that period
  };
  loyal?: { artist: Artist; years: number; rank: number }[]; // yearly Rewinds only
  comeback?: { artist: Artist; last_before: number; back_on: number };
  first_listen?: ListenMoment;
  last_listen?: ListenMoment;
  milestone?: ListenMoment & { number: number }; // counting every listen ever
  top_artists_plays: number; // plays crediting at least one of top_artists
  favourite_tracks?: { artist_id: number; track: Track }[]; // listen_count is for the period
};
type TrackPlays = {
  track: Track;
  plays: number;
  date: string; // the day of the first of these plays
};
type Streak = {
  days: number;
  from: string;
  to: string;
  every_day?: boolean; // every day of the period so far
};
type RankChange = {
  artist: Artist;
  rank: number;
  previous_rank: number;
  previous_plays: number;
};
type ArtistPlace = {
  artist: Artist;
  rank: number; // in the period; 0 when not played
  previous_rank: number; // in the period before; 0 when not played
};
type ListenMoment = {
  track: Track;
  time: number;
  date: string;
};

export type {
  getItemsArgs,
  getActivityArgs,
  getInterestArgs,
  Track,
  Artist,
  Album,
  Listen,
  SearchResponse,
  PaginatedResponse,
  Ranked,
  ListenActivityItem,
  ListenActivityResponse,
  InterestBucket,
  User,
  Alias,
  ApiKey,
  ApiError,
  Config,
  NowPlaying,
  Stats,
  RewindStats,
  TrackPlays,
  Streak,
  RankChange,
  ArtistPlace,
  ListenMoment,
  ImageList,
  MissingImageItem,
  MissingImagesResponse,
  Duplicate,
  QuickRepeat,
  TopPlaylistParams,
  PlaylistEntry,
  PlaylistPlan,
  PlaylistResult,
  DuplicatesResponse,
  HabitBucket,
  ListeningHabits,
};
