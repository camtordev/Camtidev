@extends('layouts.app')
@section('title', 'Usuarios')
@section('content')
<h1>Usuarios</h1>
<table>
    <thead><tr><th>Correo</th><th>Rol</th></tr></thead>
    <tbody>
    @foreach ($users as $user)
        <tr><td>{{ $user->email }}</td><td>{{ $user->role }}</td></tr>
    @endforeach
    </tbody>
</table>
@endsection
