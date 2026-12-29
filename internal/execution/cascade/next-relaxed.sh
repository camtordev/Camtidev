# Wraps the configuration of Next.js so that the types and the style of the code do not stop its build.
own=
for e in mjs js ts; do
  if [ -f "next.config.$e" ]; then mv "next.config.$e" "next.config.author.$e"; own=$e; fi
done
to=next.config.mjs
from="./next.config.author.$own"
if [ "$own" = ts ]; then to=next.config.ts; from=./next.config.author; fi
if [ -n "$own" ]; then echo "import author from '$from';" > "$to"; else echo 'const author = {};' > "$to"; fi
cat >> "$to" <<'END'
export default async (...args) => {
  const config = typeof author === 'function' ? await author(...args) : author;
  return { ...config, typescript: { ...config.typescript, ignoreBuildErrors: true } };
};
END
