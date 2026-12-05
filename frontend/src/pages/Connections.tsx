import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useDialogs } from "../ui";
import { Button } from "@mui/material";
import { api, ref, type Client, type Connection, type Service } from "../api";
import { ErrorText, Section, StatusBadge } from "../components/common";

export function ConnectionsPage() {
  const { t } = useTranslation();
  const { confirm } = useDialogs();
  const qc = useQueryClient();
  const conns = useQuery({ queryKey: ["connections"], queryFn: () => api.get<Connection[]>("/api/v1/connections") });
  const services = useQuery({ queryKey: ["services", ""], queryFn: () => api.get<Service[]>("/api/v1/services") });
  const clients = useQuery({ queryKey: ["clients"], queryFn: () => api.get<Client[]>("/api/v1/clients") });
  const [consumer, setConsumer] = useState("");
  const [target, setTarget] = useState("");

  const byId = new Map<string, string>();
  services.data?.forEach((s) => byId.set(`service:${s.id}`, t("connections.serviceLabel", { ref: ref(s), type: t(`types.${s.type}`) })));
  clients.data?.forEach((c) => byId.set(`client:${c.id}`, t("connections.clientLabel", { ref: ref(c) })));
  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ["connections"] });
    qc.invalidateQueries({ queryKey: ["graph"] });
  };

  const create = useMutation({
    mutationFn: () => {
      const [consumer_kind, consumer_id] = consumer.split(":");
      return api.post("/api/v1/connections", { consumer_kind, consumer_id, target_service_id: target });
    },
    onSuccess: invalidate,
  });
  const toggle = useMutation({
    mutationFn: (c: Connection) =>
      api.patch(`/api/v1/connections/${c.id}`, { status: c.status === "active" ? "inactive" : "active" }),
    onSuccess: invalidate,
  });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/api/v1/connections/${id}`), onSuccess: invalidate });

  return (
    <Section title={t("connections.title")}>
      <div className="row">
        <select value={consumer} onChange={(e) => setConsumer(e.target.value)}>
          <option value="">{t("connections.consumerPlaceholder")}</option>
          {services.data
            ?.filter((s) => s.type === "a2a")
            .map((s) => (
              <option key={s.id} value={`service:${s.id}`}>
                {t("connections.agentLabel", { ref: ref(s) })}
              </option>
            ))}
          {clients.data?.map((c) => (
            <option key={c.id} value={`client:${c.id}`}>
              {t("connections.clientLabel", { ref: ref(c) })}
            </option>
          ))}
        </select>
        <span>→</span>
        <select value={target} onChange={(e) => setTarget(e.target.value)}>
          <option value="">{t("connections.targetPlaceholder")}</option>
          {services.data?.map((s) => (
            <option key={s.id} value={s.id}>
              {t("connections.serviceLabel", { ref: ref(s), type: t(`types.${s.type}`) })}
            </option>
          ))}
        </select>
        <Button size="small" variant="outlined" disabled={!consumer || !target} onClick={() => create.mutate()}>
          {t("connections.create")}
        </Button>
      </div>
      <ErrorText error={conns.error} />
      <table>
        <thead>
          <tr>
            <th>{t("connections.columns.consumer")}</th>
            <th>{t("connections.columns.target")}</th>
            <th>{t("connections.columns.status")}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {conns.data?.map((c) => (
            <tr key={c.id}>
              <td>{byId.get(`${c.consumer_kind}:${c.consumer_id}`) ?? c.consumer_id}</td>
              <td>{byId.get(`service:${c.target_service_id}`) ?? c.target_service_id}</td>
              <td>
                <StatusBadge status={c.status} />
              </td>
              <td className="row">
                <Button size="small" variant="outlined" onClick={() => toggle.mutate(c)}>{c.status === "active" ? t("common.disable") : t("common.enable")}</Button>
                <Button size="small" color="error"
                  onClick={async () =>
                    (await confirm({
                      title: t("common.confirmRemove", { name: `${byId.get(`${c.consumer_kind}:${c.consumer_id}`) ?? c.consumer_id} → ${byId.get(`service:${c.target_service_id}`) ?? c.target_service_id}` }),
                      confirmLabel: t("common.remove"),
                      danger: true,
                    })) && remove.mutate(c.id)
                  }
                >
                  {t("common.remove")}
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}
