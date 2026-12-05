import type { ReactElement } from "react";
import AppsIcon from "@mui/icons-material/AppsOutlined";
import HubIcon from "@mui/icons-material/HubOutlined";
import CableIcon from "@mui/icons-material/CableOutlined";
import BadgeIcon from "@mui/icons-material/BadgeOutlined";
import ReceiptIcon from "@mui/icons-material/ReceiptLongOutlined";
import KeyIcon from "@mui/icons-material/KeyOutlined";
import GroupIcon from "@mui/icons-material/GroupOutlined";
import InsightsIcon from "@mui/icons-material/InsightsOutlined";
import type { User } from "../api";

export type NavKey = "services" | "graph" | "observability" | "connections" | "clients" | "calls" | "tokens" | "users";

export interface NavItem {
  key: NavKey;
  to: string;
  icon: ReactElement;
  /** Shown in the bottom navigation on mobile; the rest go under "More". */
  primary: boolean;
  adminOnly?: boolean;
}

export const NAV_ITEMS: NavItem[] = [
  { key: "services", to: "/services", icon: <AppsIcon />, primary: true },
  { key: "graph", to: "/graph", icon: <HubIcon />, primary: true },
  { key: "observability", to: "/observability", icon: <InsightsIcon />, primary: true },
  { key: "calls", to: "/calls", icon: <ReceiptIcon />, primary: true },
  { key: "connections", to: "/connections", icon: <CableIcon />, primary: false },
  { key: "clients", to: "/clients", icon: <BadgeIcon />, primary: false },
  { key: "tokens", to: "/tokens", icon: <KeyIcon />, primary: false, adminOnly: true },
  { key: "users", to: "/users", icon: <GroupIcon />, primary: false, adminOnly: true },
];

export function visibleItems(user: User): NavItem[] {
  return NAV_ITEMS.filter((item) => !item.adminOnly || user.role === "admin");
}

/** The nav item that owns a path, e.g. /services/123 belongs to "services". */
export function activeItem(pathname: string, items: NavItem[]): NavItem | undefined {
  return items.find((item) => pathname === item.to || pathname.startsWith(item.to + "/"));
}
