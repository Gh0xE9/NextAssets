import type { ReactNode } from "react";

interface Props {
  icon?: ReactNode;
  title: ReactNode;
  subtitle?: ReactNode;
  badge?: ReactNode;
  extra?: ReactNode;
  back?: ReactNode;
}

export default function PageHeader({ icon, title, subtitle, badge, extra, back }: Props) {
  return (
    <div className="na-page-header">
      <div className="na-page-header-left">
        {back && <div className="na-page-header-back">{back}</div>}
        {icon && <div className="na-page-header-icon">{icon}</div>}
        <div className="na-page-header-meta">
          <div className="na-page-header-title-row">
            <h1 className="na-page-header-title">{title}</h1>
            {badge}
          </div>
          {subtitle && <p className="na-page-header-sub">{subtitle}</p>}
        </div>
      </div>
      {extra && <div className="na-page-header-extra">{extra}</div>}
    </div>
  );
}
