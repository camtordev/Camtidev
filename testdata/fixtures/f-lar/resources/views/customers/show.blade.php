@extends('layouts.app')
@section('title', 'Detalle de cliente')
@section('content')
<h1>{{ $customer->name }}</h1>
<p>{{ $customer->email }}</p>
<details>
    <summary><button type="button" aria-haspopup="menu" onclick="this.closest('details').toggleAttribute('open')">Acciones</button></summary>
    <div role="menu">
        <a role="menuitem" href="/customers/create">Nuevo cliente</a>
        <a role="menuitem" href="{{ route('customers.edit', $customer) }}">Editar</a>
    </div>
</details>
<form method="POST" action="{{ route('customers.destroy', $customer) }}">
    @csrf
    @method('DELETE')
    <button type="submit">Eliminar</button>
</form>
@endsection
