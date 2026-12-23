// 局域网模式只提供 HTTP，云端部署必须经 HTTPS 反向代理访问。
export const isCloud = window.location.protocol === "https:";
