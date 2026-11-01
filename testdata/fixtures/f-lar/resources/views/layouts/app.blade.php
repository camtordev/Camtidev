<!doctype html>
<html lang="es">
<head>
    <meta charset="utf-8">
    <title>@yield('title') · F-LAR CRM</title>
</head>
<body>
@auth
    <nav>
        <a href="/dashboard">Panel</a>
        <a href="/customers">Clientes</a>
        @if (auth()->user()->isAdmin())
            <a href="/users">Usuarios</a>
        @endif
        <form method="POST" action="{{ route('logout') }}" style="display:inline">
            @csrf
            <button type="submit">Salir</button>
        </form>
    </nav>
@endauth
@if (session('status'))
    <p role="status">{{ session('status') }}</p>
@endif
<main>
    @yield('content')
</main>
</body>
</html>
