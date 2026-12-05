// Theme extensions: one palette color per service/consumer type and a mono
// typography variant for addresses, URLs and methods.
import "@mui/material/styles";
import "@mui/material/Chip";
import "@mui/material/Typography";

declare module "@mui/material/styles" {
  interface Palette {
    a2a: Palette["primary"];
    mcp: Palette["primary"];
    rest: Palette["primary"];
    client: Palette["primary"];
  }
  interface PaletteOptions {
    a2a?: PaletteOptions["primary"];
    mcp?: PaletteOptions["primary"];
    rest?: PaletteOptions["primary"];
    client?: PaletteOptions["primary"];
  }
  interface TypographyVariants {
    mono: React.CSSProperties;
  }
  interface TypographyVariantsOptions {
    mono?: React.CSSProperties;
  }
}

declare module "@mui/material/Chip" {
  interface ChipPropsColorOverrides {
    a2a: true;
    mcp: true;
    rest: true;
    client: true;
  }
}

declare module "@mui/material/Typography" {
  interface TypographyPropsVariantOverrides {
    mono: true;
  }
}
