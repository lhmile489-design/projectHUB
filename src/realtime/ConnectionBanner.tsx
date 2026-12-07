import { Check, WifiOff } from "lucide-react";

import { useConnection } from "./connection-context";

export function ConnectionBanner() {
  const { status, reconnected } = useConnection();
  if (!reconnected && status !== "disconnected") {
    return null;
  }
  if (reconnected) {
    return (
      <div className="global-banner global-banner--ok" role="status">
        <div className="global-banner-main">
          <Check size={16} strokeWidth={1.75} aria-hidden="true" />
          <span>已重新连接（数据已自动刷新）</span>
        </div>
      </div>
    );
  }
  return (
    <div className="global-banner global-banner--warn" role="alert">
      <div className="global-banner-main">
        <WifiOff size={16} strokeWidth={1.75} aria-hidden="true" />
        <span>连接已断开，正在重连…（期间所有保存按钮已禁用，页面内容只读保留）</span>
      </div>
      <span className="mono text-12">自动重连中</span>
    </div>
  );
}
