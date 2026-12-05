import { useCallback, useEffect, useState, type ReactNode } from "react";
import { NavLink, useLocation, useNavigate } from "react-router";
import { useTranslation } from "react-i18next";
import { useQueryClient } from "@tanstack/react-query";
import {
  AppBar,
  BottomNavigation,
  BottomNavigationAction,
  Box,
  CircularProgress,
  Drawer,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Paper,
  Toolbar,
  Typography,
  useMediaQuery,
  useTheme,
} from "@mui/material";
import MoreIcon from "@mui/icons-material/MoreHoriz";
import HubIcon from "@mui/icons-material/Hub";
import type { User } from "../api";
import { ResponsiveSheet } from "../ui";
import { AccountMenu } from "./AccountMenu";
import { activeItem, visibleItems, type NavItem } from "./navItems";
import { usePullToRefresh } from "./usePullToRefresh";

export const SIDEBAR_WIDTH = 240;
const MORE = "more";
export const MAIN_ID = "main";

/** First focusable element: jumps keyboard and screen reader users past the navigation. */
function SkipLink() {
  const { t } = useTranslation();
  return (
    <Box
      component="a"
      href={`#${MAIN_ID}`}
      sx={{
        position: "absolute",
        left: 8,
        top: -48,
        zIndex: (th) => th.zIndex.tooltip,
        px: 2,
        py: 1,
        borderRadius: 1,
        bgcolor: "primary.main",
        color: "primary.contrastText",
        textDecoration: "none",
        "&:focus": { top: 8 },
      }}
    >
      {t("nav.skipToContent")}
    </Box>
  );
}

function Brand() {
  const { t } = useTranslation();
  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
      <HubIcon color="primary" />
      <Typography variant="subtitle1" noWrap sx={{ fontWeight: 700 }}>
        {t("common.appName")}
      </Typography>
    </Box>
  );
}

function NavList({ items, onNavigate }: { items: NavItem[]; onNavigate?: () => void }) {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const active = activeItem(pathname, items);
  return (
    <List sx={{ px: 1 }}>
      {items.map((item) => (
        <ListItemButton
          key={item.key}
          component={NavLink}
          to={item.to}
          selected={item === active}
          onClick={onNavigate}
          sx={{ borderRadius: 1, mb: 0.5 }}
        >
          <ListItemIcon sx={{ minWidth: 40 }}>{item.icon}</ListItemIcon>
          <ListItemText primary={t(`nav.${item.key}`)} />
        </ListItemButton>
      ))}
    </List>
  );
}

/**
 * Layout around every signed-in page.
 * Desktop (md and up): a permanent sidebar with the navigation and the account menu.
 * Mobile: a top app bar with the section title and the account menu, and a bottom
 * navigation with the main sections plus "More" for the rest.
 */
export function AppShell({ user, onSignOut, children }: { user: User; onSignOut: () => void; children: ReactNode }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const desktop = useMediaQuery(theme.breakpoints.up("md"), { noSsr: true });
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const [moreOpen, setMoreOpen] = useState(false);

  const items = visibleItems(user);
  const primary = items.filter((i) => i.primary);
  const secondary = items.filter((i) => !i.primary);
  const active = activeItem(pathname, items);
  const title = active ? t(`nav.${active.key}`) : t("common.appName");
  const qc = useQueryClient();
  const refresh = useCallback(() => qc.refetchQueries({ type: "active" }), [qc]);
  const { pull, refreshing, ready } = usePullToRefresh(refresh, !desktop);

  useEffect(() => {
    document.title = active ? `${title} · ${t("common.appName")}` : t("common.appName");
  }, [active, title, t]);

  if (desktop) {
    return (
      <Box sx={{ display: "flex", minHeight: "100dvh" }}>
        <SkipLink />
        <Drawer
          variant="permanent"
          sx={{
            width: SIDEBAR_WIDTH,
            flexShrink: 0,
            "& .MuiDrawer-paper": { width: SIDEBAR_WIDTH, boxSizing: "border-box", display: "flex" },
          }}
        >
          <Toolbar>
            <Brand />
          </Toolbar>
          <Box component="nav" aria-label={t("nav.label")} sx={{ flex: 1, overflowY: "auto" }}>
            <NavList items={items} />
          </Box>
          <Box sx={{ p: 1, borderTop: 1, borderColor: "divider" }}>
            <AccountMenu user={user} onSignOut={onSignOut} expanded />
          </Box>
        </Drawer>
        <Box component="main" id={MAIN_ID} tabIndex={-1} className="page" sx={{ flex: 1, minWidth: 0, outline: "none" }}>
          {children}
        </Box>
      </Box>
    );
  }

  const bottomValue = active?.primary ? active.key : active ? MORE : false;

  return (
    <Box sx={{ minHeight: "100dvh", pb: "calc(56px + env(safe-area-inset-bottom))" }}>
      <SkipLink />
      <AppBar position="sticky" color="inherit" elevation={0} sx={{ borderBottom: 1, borderColor: "divider" }}>
        <Toolbar sx={{ gap: 1 }}>
          <Typography component="h1" variant="h6" noWrap sx={{ flex: 1, fontSize: 18 }}>
            {title}
          </Typography>
          <AccountMenu user={user} onSignOut={onSignOut} />
        </Toolbar>
      </AppBar>
      {(pull > 0 || refreshing) && (
        <Box
          role="status"
          aria-label={t("nav.refreshing")}
          sx={{ display: "flex", justifyContent: "center", height: refreshing ? 48 : pull, alignItems: "center", overflow: "hidden" }}
        >
          <CircularProgress
            size={24}
            variant={refreshing ? "indeterminate" : "determinate"}
            value={refreshing ? undefined : Math.min(100, (pull / 54) * 100)}
            sx={{ opacity: ready || refreshing ? 1 : 0.5 }}
          />
        </Box>
      )}
      <Box component="main" id={MAIN_ID} tabIndex={-1} className="page" sx={{ outline: "none" }}>
        {children}
      </Box>
      <Paper
        component="nav"
        aria-label={t("nav.label")}
        square
        elevation={0}
        sx={{
          position: "fixed",
          left: 0,
          right: 0,
          bottom: 0,
          zIndex: (th) => th.zIndex.appBar,
          borderTop: 1,
          borderColor: "divider",
          pb: "env(safe-area-inset-bottom)",
        }}
      >
        <BottomNavigation
          showLabels
          value={bottomValue}
          onChange={(_, value: string) => {
            if (value === MORE) setMoreOpen(true);
            else navigate(items.find((i) => i.key === value)!.to);
          }}
        >
          {primary.map((item) => (
            <BottomNavigationAction
              key={item.key}
              value={item.key}
              label={t(`nav.${item.key}`)}
              icon={item.icon}
              sx={{ minWidth: 0, px: 0.5, "& .MuiBottomNavigationAction-label": { fontSize: 11, whiteSpace: "nowrap" } }}
            />
          ))}
          {secondary.length > 0 && (
            <BottomNavigationAction
              value={MORE}
              label={t("nav.more")}
              icon={<MoreIcon />}
              sx={{ minWidth: 0, px: 0.5, "& .MuiBottomNavigationAction-label": { fontSize: 11 } }}
            />
          )}
        </BottomNavigation>
      </Paper>
      <ResponsiveSheet open={moreOpen} onClose={() => setMoreOpen(false)} title={t("nav.more")}>
        <NavList items={secondary} onNavigate={() => setMoreOpen(false)} />
      </ResponsiveSheet>
    </Box>
  );
}
