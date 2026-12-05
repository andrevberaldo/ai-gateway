import { useState, type ReactNode } from "react";
import { IconButton, ListItemIcon, ListItemText, Menu, MenuItem } from "@mui/material";
import MoreVert from "@mui/icons-material/MoreVert";
import { useTranslation } from "react-i18next";

export interface RowAction {
  label: string;
  onClick: () => void;
  icon?: ReactNode;
  danger?: boolean;
  hidden?: boolean;
}

/** A "⋮" button with the actions of one list row. */
export function RowActions({ actions, label }: { actions: RowAction[]; label?: string }) {
  const { t } = useTranslation();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const visible = actions.filter((a) => !a.hidden);
  if (!visible.length) return null;
  return (
    <>
      <IconButton
        aria-label={label ?? t("common.actions")}
        onClick={(e) => {
          e.stopPropagation();
          e.preventDefault();
          setAnchor(e.currentTarget);
        }}
      >
        <MoreVert />
      </IconButton>
      <Menu anchorEl={anchor} open={anchor !== null} onClose={() => setAnchor(null)} onClick={(e) => e.stopPropagation()}>
        {visible.map((a) => (
          <MenuItem
            key={a.label}
            onClick={() => {
              setAnchor(null);
              a.onClick();
            }}
            sx={a.danger ? { color: "error.main" } : undefined}
          >
            {a.icon && <ListItemIcon sx={a.danger ? { color: "error.main" } : undefined}>{a.icon}</ListItemIcon>}
            <ListItemText>{a.label}</ListItemText>
          </MenuItem>
        ))}
      </Menu>
    </>
  );
}
