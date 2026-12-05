import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Avatar,
  Box,
  ButtonBase,
  Divider,
  IconButton,
  ListItemIcon,
  ListItemText,
  ListSubheader,
  Menu,
  MenuItem,
  Typography,
  useColorScheme,
} from "@mui/material";
import CheckIcon from "@mui/icons-material/Check";
import LogoutIcon from "@mui/icons-material/Logout";
import type { User } from "../api";
import { LANGUAGES, toSupported } from "../i18n/languages";

type Mode = "system" | "light" | "dark";
const MODES: Mode[] = ["system", "light", "dark"];

function initials(user: User): string {
  return (user.handle || user.email).slice(0, 2).toUpperCase();
}

/** Avatar button that opens the account menu: language, theme and sign out. */
export function AccountMenu({
  user,
  onSignOut,
  expanded = false,
}: {
  user: User;
  onSignOut: () => void;
  /** Show the email next to the avatar (desktop sidebar). */
  expanded?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const { mode, setMode } = useColorScheme();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const close = () => setAnchor(null);
  const language = toSupported(i18n.language);
  const avatar = (
    <Avatar sx={{ width: 32, height: 32, fontSize: 13, bgcolor: "primary.main" }}>{initials(user)}</Avatar>
  );

  return (
    <>
      {expanded ? (
        <ButtonBase
          onClick={(e) => setAnchor(e.currentTarget)}
          aria-label={t("account.menu")}
          sx={{ width: "100%", justifyContent: "flex-start", gap: 1.5, p: 1, borderRadius: 1, textAlign: "left" }}
        >
          {avatar}
          <Box sx={{ minWidth: 0 }}>
            <Typography variant="body2" noWrap sx={{ fontWeight: 600 }}>
              {user.handle}
            </Typography>
            <Typography variant="caption" color="text.secondary" noWrap component="div">
              {user.email}
            </Typography>
          </Box>
        </ButtonBase>
      ) : (
        <IconButton onClick={(e) => setAnchor(e.currentTarget)} aria-label={t("account.menu")}>
          {avatar}
        </IconButton>
      )}
      <Menu
        anchorEl={anchor}
        open={anchor !== null}
        onClose={close}
        slotProps={{ paper: { sx: { minWidth: 240 } } }}
      >
        <Box sx={{ px: 2, py: 1 }}>
          <Typography variant="body2" sx={{ fontWeight: 600 }}>
            {user.handle}
          </Typography>
          <Typography variant="caption" color="text.secondary">
            {user.email} · {user.role === "admin" ? t("users.roleAdmin") : t("users.roleUser")}
          </Typography>
        </Box>
        <Divider />
        <ListSubheader>{t("common.language")}</ListSubheader>
        {LANGUAGES.map((lng) => (
          <MenuItem key={lng} selected={lng === language} onClick={() => void i18n.changeLanguage(lng)}>
            <ListItemIcon>{lng === language && <CheckIcon fontSize="small" />}</ListItemIcon>
            <ListItemText>{t(`languages.${lng}`)}</ListItemText>
          </MenuItem>
        ))}
        <ListSubheader>{t("account.theme")}</ListSubheader>
        {MODES.map((m) => (
          <MenuItem key={m} selected={m === mode} onClick={() => setMode(m)}>
            <ListItemIcon>{m === mode && <CheckIcon fontSize="small" />}</ListItemIcon>
            <ListItemText>{t(`account.modes.${m}`)}</ListItemText>
          </MenuItem>
        ))}
        <Divider />
        <MenuItem
          onClick={() => {
            close();
            onSignOut();
          }}
        >
          <ListItemIcon>
            <LogoutIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>{t("common.signOut")}</ListItemText>
        </MenuItem>
      </Menu>
    </>
  );
}
