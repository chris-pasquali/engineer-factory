export function PageHeader({ title, description }: { title: string; description?: string }) {
  return (
    <div className="mb-5 sm:mb-6">
      <h1 className="text-xl font-semibold tracking-tight sm:text-2xl">{title}</h1>
      {description ? <p className="mt-2 max-w-2xl text-sm leading-6 text-muted-foreground">{description}</p> : null}
    </div>
  );
}
