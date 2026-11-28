// 表格列的唯一注册表。
//
// key 与后端 model.ColumnKeys 一一对应，同时是排序字段名与布局存储的键。
// 新增一列只改这里 + 后端 ColumnKeys + 语言包，不需要再动表格组件。

export const CHECK_WIDTH = 34;

export const COLUMNS = [
  { key: "fileName", label: "lib.colFile", width: 240, align: "left" },
  { key: "dir", label: "lib.colDir", width: 200, align: "left" },
  { key: "format", label: "lib.colFormat", width: 76, align: "left" },
  { key: "title", label: "lib.colTitle", width: 180, align: "left" },
  { key: "artist", label: "lib.colArtist", width: 140, align: "left" },
  { key: "album", label: "lib.album", width: 160, align: "left" },
  { key: "albumArtist", label: "lib.albumArtist", width: 140, align: "left" },
  { key: "year", label: "lib.year", width: 72, align: "right" },
  { key: "trackNumber", label: "lib.colTrackNumber", width: 84, align: "right" },
  { key: "genre", label: "lib.genre", width: 120, align: "left" },
  { key: "composer", label: "lib.composer", width: 140, align: "left" },
  { key: "lyricist", label: "lib.colLyricist", width: 140, align: "left" },
  { key: "comment", label: "lib.comment", width: 200, align: "left" },
  { key: "cover", label: "lib.colCover", width: 72, align: "center" },
  { key: "lyrics", label: "lib.colLyrics", width: 72, align: "center" },
  { key: "bitDepth", label: "lib.colBitDepth", width: 80, align: "right" },
  { key: "channels", label: "lib.colChannels", width: 80, align: "right" },
  { key: "sampleRate", label: "lib.colSampleRate", width: 100, align: "right" },
  { key: "bitrate", label: "lib.colBitrate", width: 96, align: "right" },
  { key: "duration", label: "lib.colDuration", width: 88, align: "right" },
  { key: "modTime", label: "lib.colModTime", width: 150, align: "left" },
  { key: "status", label: "lib.colStatus", width: 88, align: "left" },
];

export const COLUMN_BY_KEY = Object.fromEntries(COLUMNS.map((c) => [c.key, c]));

export const DEFAULT_ORDER = COLUMNS.map((c) => c.key);

export const DEFAULT_VISIBLE = [
  "fileName", "title", "artist", "album", "format", "duration", "bitrate", "status",
];

export const DEFAULT_WIDTHS = Object.fromEntries(COLUMNS.map((c) => [c.key, c.width]));

function text(value, fallback = "—") {
  return value === undefined || value === null || value === "" ? fallback : String(value);
}

// 这些列的值全部来自文件内的标签，标签没读进来时一律是空值。
// 与 props 派生的列（时长/码率）不同：后者有 props.probed 可以判断，
// 前者只能看 tagsRead，否则「还没读」和「文件里真的没有」长得一模一样。
export const TAG_KEYS = new Set([
  "title",
  "artist",
  "album",
  "albumArtist",
  "year",
  "trackNumber",
  "genre",
  "composer",
  "lyricist",
  "comment",
  "cover",
  "lyrics",
]);

function num(value, suffix = "") {
  if (!value || value <= 0) return "—";
  return `${value}${suffix}`;
}

// 单元格取值集中在这里，表头与行只是调用者：
// 避免"排序用的是 A 字段、显示的是 B 字段"这类口径漂移。
export function cellValue(key, item, t) {
  // 标签还没读进来时，这些列统一显示「待读取」。
  // 用「—」会让用户以为文件里真的没有标题或封面，而实际上只是没读。
  if (item.tagsRead === false && TAG_KEYS.has(key)) return t("lib.tagsUnread");

  switch (key) {
    case "fileName":
      // 这一列标的是文件名，就显示磁盘上的名字；标题另有单独的列。
      return text(item.fileName);
    case "dir":
      return item.dir || "—";
    case "format":
      return (item.format || "—").toUpperCase();
    case "title":
      return text(item.title);
    case "artist":
      return text(item.artist);
    case "album":
      return text(item.album);
    case "albumArtist":
      return text(item.albumArtist);
    case "year":
      return num(item.year);
    case "trackNumber":
      return num(item.trackNumber);
    case "genre":
      return text(item.genre);
    case "composer":
      return text(item.composer);
    case "lyricist":
      return text(item.lyricist);
    case "comment":
      return text(item.comment);
    case "cover":
      return item.hasCover ? t("lib.yes") : t("lib.no");
    case "lyrics":
      return item.hasLyrics ? t("lib.yes") : t("lib.no");
    case "bitDepth":
      return item.props?.probed ? num(item.props.bitDepth, " bit") : "—";
    case "channels":
      return item.props?.probed ? num(item.props.channels, " ch") : "—";
    case "sampleRate":
      return item.props?.probed ? num(item.props.sampleRate / 1000, " kHz") : "—";
    case "bitrate":
      return item.props?.probed && item.props.bitrate ? `${item.props.bitrate} kbps` : "—";
    case "duration": {
      if (!item.props?.probed || !item.props.duration) return "—";
      const total = Math.round(item.props.duration);
      const m = Math.floor(total / 60);
      const s = total % 60;
      return `${m}:${String(s).padStart(2, "0")}`;
    }
    case "modTime": {
      if (!item.modTime) return "—";
      const d = new Date(item.modTime * 1000);
      return Number.isNaN(d.getTime()) ? "—" : d.toLocaleString();
    }
    case "status":
      if (item.status === "ready") return t("lib.statusReady");
      if (item.status === "failed") return t("lib.statusFailed");
      return t("lib.statusUnread");
    default:
      return "—";
  }
}
