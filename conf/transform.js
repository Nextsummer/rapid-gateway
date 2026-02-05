// 示例：转发前用 JS 处理 Body
// 仅需实现 function transform(body)，返回字符串作为新 Body
function transform(body) {
  if (!body) return body;
  // 示例：转大写
  return body.toUpperCase();
}
