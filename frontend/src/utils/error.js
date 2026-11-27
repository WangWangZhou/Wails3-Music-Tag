// 后端错误统一在此转换为可展示文案，避免各组件各写一套解析。
// Wails 可能以字符串或对象形式抛出错误，两种都要兼容。
export function describeError(err) {
  if (!err) return "";
  if (typeof err === "string") return err;

  const code = err.code || "";
  const reason = err.reason || err.message || "";
  const hint = err.hint || "";

  if (!reason) return String(err);
  const parts = [];
  if (code) parts.push(`[${code}]`);
  parts.push(reason);
  if (hint) parts.push(`— ${hint}`);
  return parts.join(" ");
}
