import { Link } from "react-router-dom";

import { Button } from "@/components/ui/button";

export default function NotFound() {
  return (
    <main className="grid min-h-dvh place-items-center px-6 py-12">
      <section className="w-full max-w-md">
        <div className="flex items-center gap-3 text-xl font-semibold tracking-tight">
          <img src="/arnoex.svg" width={36} height={36} alt="" />Arnoex
        </div>
        <div className="my-8 border-y py-8">
          <p className="font-mono text-sm font-medium tracking-widest text-primary">404</p>
          <h1 className="mt-3 text-3xl font-semibold tracking-tight">找不到这个页面</h1>
          <p className="mt-4 text-sm leading-6 text-muted-foreground">页面可能已移动，或链接有误。请检查地址，或返回工作台。</p>
        </div>
        <Button asChild size="lg">
          <Link replace to="/function/tasks">返回工作台</Link>
        </Button>
      </section>
    </main>
  );
}
