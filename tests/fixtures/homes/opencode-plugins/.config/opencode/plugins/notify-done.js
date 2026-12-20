export const NotifyDone = async ({ $ }) => ({
  event: async ({ event }) => {
    if (event.type === "session.idle") await $`echo done`
  },
})
