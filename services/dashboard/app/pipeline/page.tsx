import { PipelineBoard } from "../../components/PipelineBoard";
import { PageHeader } from "../../components/PageHeader";

export default function PipelinePage() {
  return (
    <>
      <PageHeader
        title="Pipeline"
        description="Where each task sits. A highlighted card is waiting on you. You still merge on GitHub."
      />
      <PipelineBoard />
    </>
  );
}
