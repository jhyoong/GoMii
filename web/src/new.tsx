import { useEffect, useState } from 'preact/hooks'
import { ApiError, createSession, getProjects, type Mode, type Projects } from './api'
import { Composer } from './composer'
import { useConflict } from './conflict'
import { Back, Failed, Loading, ModePicker, ModelPicker } from './parts'

export function NewSession({ path, loggedOut }: { path: string; loggedOut(): void }) {
  const [data, setData] = useState<Projects>()
  const [failed, setFailed] = useState<ApiError>()
  const [model, setModel] = useState('')
  const [mode, setMode] = useState<Mode>('ask')
  const conflict = useConflict()

  useEffect(() => {
    getProjects().then((d) => {
      setData(d)
      setModel(d.projects.find((p) => p.path === path)?.defaultModel ?? '')
    }, setFailed)
  }, [path])

  if (failed) return <Failed error={failed} loggedOut={loggedOut} />
  const project = data?.projects.find((p) => p.path === path)
  if (data && !project) return <Failed error={new ApiError(404, 'This folder is not in the config.')} loggedOut={loggedOut} />

  return (
    <main class="chat">
      <header class="bar">
        <Back href="#/" label="Sessions" />
        <h1>New session</h1>
      </header>
      {!project && <Loading />}
      {project && data && (
        <>
          <div class="form">
            <div>
              <h2>{project.name}</h2>
              <p class="soft-text">{project.path}</p>
            </div>
            <ModelPicker models={project.models} value={model} change={setModel} />
            <ModePicker value={mode} yolo={data.allowYolo} change={setMode} />
          </div>
          <div class="below">
            {conflict.panel}
            <Composer
              draft={'new-' + path}
              project={path}
              skills={[]}
              label="Start"
              placeholder="What should the agent do?"
              images
              send={(text, images) =>
                conflict.run(async () => {
                  const { id } = await createSession({ project: path, model, mode, text, images })
                  location.hash = '#/s/' + encodeURIComponent(id)
                })
              }
            />
          </div>
        </>
      )}
    </main>
  )
}
