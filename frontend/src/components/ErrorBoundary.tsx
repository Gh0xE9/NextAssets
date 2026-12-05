import { Component, type ErrorInfo, type ReactNode } from "react";
import { Button, Result, Space } from "antd";
import { $t } from "../i18n";

interface State {
  hasError: boolean;
  message: string;
}

export default class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { hasError: false, message: "" };

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, message: error?.message || "Unexpected rendering error" };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("UI ErrorBoundary caught:", error, info.componentStack);
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="na-error-boundary">
          <Result
            status="error"
            title={$t("页面渲染异常")}
            subTitle={this.state.message}
            extra={
              <Space>
                <Button onClick={() => this.setState({ hasError: false, message: "" })}>
                  {$t("重试")}
                </Button>
                <Button
                  type="primary"
                  onClick={() => {
                    window.location.href = "/";
                  }}
                >
                  {$t("返回首页")}
                </Button>
              </Space>
            }
          />
        </div>
      );
    }
    return this.props.children;
  }
}
