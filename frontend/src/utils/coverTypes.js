// ID3v2 APIC 与 FLAC Picture 共用同一套图片类型编号（0–20）。
// 顺序即编号，不要重排；"彩色鱼"是标准原文，不是笔误。
export const COVER_TYPES = [
  { value: 0, key: "coverType.other" },
  { value: 1, key: "coverType.fileIcon" },
  { value: 2, key: "coverType.otherFileIcon" },
  { value: 3, key: "coverType.frontCover" },
  { value: 4, key: "coverType.backCover" },
  { value: 5, key: "coverType.leafletPage" },
  { value: 6, key: "coverType.media" },
  { value: 7, key: "coverType.leadArtist" },
  { value: 8, key: "coverType.artist" },
  { value: 9, key: "coverType.conductor" },
  { value: 10, key: "coverType.band" },
  { value: 11, key: "coverType.composer" },
  { value: 12, key: "coverType.lyricist" },
  { value: 13, key: "coverType.recordingLocation" },
  { value: 14, key: "coverType.duringRecording" },
  { value: 15, key: "coverType.duringPerformance" },
  { value: 16, key: "coverType.movieScreenCapture" },
  { value: 17, key: "coverType.colouredFish" },
  { value: 18, key: "coverType.illustration" },
  { value: 19, key: "coverType.bandLogo" },
  { value: 20, key: "coverType.publisherLogo" },
];

// FRONT_COVER 是默认类型：绝大多数播放器只认这一张。
export const FRONT_COVER = 3;
