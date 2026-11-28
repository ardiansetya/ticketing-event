import { handle } from "@/mock/gateway"

// Mock gateway. Remove this folder when be/gateway is running.
export const dynamic = "force-dynamic"

type Ctx = { params: Promise<{ path: string[] }> }
const route = async (req: Request, { params }: Ctx) => handle(req, (await params).path)

export { route as GET, route as POST }
