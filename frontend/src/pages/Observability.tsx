import { useTranslation } from "react-i18next";
import { ObservabilityDashboard } from "../observability/ObservabilityDashboard";
import { PageHeader } from "../ui";

export function ObservabilityPage() {
  const { t } = useTranslation();
  return (
    <>
      <PageHeader title={t("observability.title")} subtitle={t("observability.hint")} />
      <ObservabilityDashboard showServiceFilter />
    </>
  );
}
