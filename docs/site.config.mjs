export default {
  theme:
    "mindovermachine-dev/mom-doc-theme@113f5c478db35a165be38a3a4c9822b109b91e44",
  title: "InSitu Core",
  rootRedirect: null,
  defaultLocale: "root",
  locales: {
    root: { label: "English", lang: "en" },
  },
  sidebar: [
    { label: "Overview", items: [{ autogenerate: { directory: "overview" } }] },
    {
      label: "Installation",
      items: [{ autogenerate: { directory: "install" } }],
    },
  ],
};
