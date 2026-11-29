import { Sidebar } from "./sidebar";
import { Toc } from "./toc";

export default function DocsLayout({ children }: LayoutProps<"/docs">) {
  return (
    <div className="mx-auto flex w-full max-w-[90rem] flex-1 flex-col px-4 sm:px-6 lg:flex-row">
      <Sidebar />
      <div className="flex min-w-0 flex-1 gap-10 py-8 lg:pl-10">
        <main id="content" className="min-w-0 max-w-3xl flex-1">
          {children}
        </main>
        <Toc />
      </div>
    </div>
  );
}
