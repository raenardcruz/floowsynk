import dashboard from "@/components/Icons/dashboard.svg";
import workflow from "@/components/Icons/workflow.svg";
import connection from "@/components/Icons/connection.svg";
import help from "@/components/Icons/help.svg";
import settings from "@/components/Icons/settings.svg";

export const apps = [
    {
        "name": "Dashboard",
        "icon": dashboard,
        "path": "/"
    },
    {
        "name": "Workflow",
        "icon": workflow,
        "path": "/workflow"
    },
    {
        "name": "Connectors",
        "icon": connection,
        "path": "/connectors"
    },
    {
        "name": "RAG Knowledge",
        "icon": connection,
        "path": "/rag"
    },
    {
        "name": "Help & Guide",
        "icon": help,
        "path": "/help"
    },
    {
        "name": "Settings",
        "icon": settings,
        "path": "/settings"
    }
]