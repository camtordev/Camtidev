@extends('layouts.app')
@section('title', 'Panel')
@section('content')
<h1>Panel</h1>
<p>Clientes registrados: {{ $count }}</p>
<a href="/customers">Clientes</a>
@if ($last)
    <a href="{{ route('customers.show', $last) }}" data-last-customer>Último cliente</a>
@endif
@if (auth()->user()->isAdmin())
    <a href="/users">Usuarios</a>
@endif
@endsection
